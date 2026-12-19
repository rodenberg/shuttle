package importers

import (
	"reflect"
	"strings"
	"testing"

	"shuttle/src/domain"
)

// fileZillaHome writes a site manager with two folders and a duplicate.
func fileZillaHome(t *testing.T) string {
	home := t.TempDir()
	writeFile(t, home, ".config/filezilla/sitemanager.xml", fileZillaDocumentXML(
		fileZillaServerXML("prod", "1", "1", base64Password)+
			`<Folder>Clients`+
			fileZillaServerXML("acme", "4", "1", base64Password)+
			fileZillaServerXML("vendor", "6", "1", `<Pass encoding="crypt">eA==</Pass>`)+
			`</Folder>`))
	return home
}

func TestDiscoverCountsEachSourceFound(t *testing.T) {
	home := fileZillaHome(t)
	writeFile(t, home, ".ssh/config", sshConfigurationFixture)
	writeFile(t, home, ".aws/config", awsConfigFixture)
	service := NewService(&fakeStore{}, home, nil)

	counts := map[string]int{}
	for _, discovery := range service.Discover() {
		if discovery.Label == "" || discovery.Location == "" {
			t.Fatalf("discovery %+v", discovery)
		}
		counts[discovery.Source] = discovery.Count
	}
	expected := map[string]int{SourceSSH: 3, SourceAWS: 4, SourceFileZilla: 3}
	if !reflect.DeepEqual(counts, expected) {
		t.Fatalf("counts %v, expected %v", counts, expected)
	}
	if empty := NewService(&fakeStore{}, t.TempDir(), nil).Discover(); len(empty) != 0 {
		t.Fatalf("an empty home found %v", empty)
	}
}

func TestPreviewMarksExistingAndRenamesDuplicates(t *testing.T) {
	store := &fakeStore{connections: []domain.Connection{
		{Name: "PROD", Protocol: domain.ProtocolFTP, Host: "elsewhere"},
		{Name: "acme-old", Protocol: domain.ProtocolFTP, Host: "acme.example.com", Port: 2121, User: "deploy"},
	}}
	candidates, err := NewService(store, fileZillaHome(t), nil).Preview(SourceFileZilla)
	if err != nil {
		t.Fatal(err)
	}
	indexed := map[string]Candidate{}
	keys := map[string]bool{}
	for _, candidate := range candidates {
		indexed[candidate.Connection.Name] = candidate
		if candidate.Source != SourceFileZilla || keys[candidate.Key] {
			t.Fatalf("candidate %+v", candidate)
		}
		keys[candidate.Key] = true
	}
	if prod, present := indexed["prod (2)"]; !present || !prod.AlreadyExists {
		t.Fatalf("prod: %+v in %v", prod, candidates)
	}
	if acme := indexed["acme"]; !acme.AlreadyExists || acme.Folder != "Clients" {
		t.Fatalf("acme %+v", acme)
	}
	if vendor := indexed["vendor"]; vendor.AlreadyExists || vendor.HasPassword || !strings.Contains(vendor.Note, "master password") {
		t.Fatalf("vendor %+v", vendor)
	}
}

func TestPreviewNeverCarriesSecrets(t *testing.T) {
	candidates, err := NewService(&fakeStore{}, fileZillaHome(t), nil).Preview(SourceFileZilla)
	if err != nil {
		t.Fatal(err)
	}
	for _, candidate := range candidates {
		if candidate.Connection.Name == "prod" && !candidate.HasPassword {
			t.Fatal("prod has a password to move")
		}
		if candidate.Connection.HasSecret || strings.Contains(candidate.Connection.Notes+candidate.Note, "s3cret") {
			t.Fatalf("candidate %+v carries a secret", candidate)
		}
	}
}

func TestImportSavesSelectedWithSecretsAndFolders(t *testing.T) {
	store := &fakeStore{connections: []domain.Connection{{Name: "prod", Protocol: domain.ProtocolFTP, Host: "elsewhere"}}}
	publisher := &recordingPublisher{}
	service := NewService(store, fileZillaHome(t), publisher)
	candidates, err := service.Preview(SourceFileZilla)
	if err != nil {
		t.Fatal(err)
	}
	keys := []string{}
	for _, candidate := range candidates {
		keys = append(keys, candidate.Key)
	}

	result, err := service.Import(SourceFileZilla, "", keys)
	if err != nil {
		t.Fatal(err)
	}
	if result.Imported != 3 || result.Skipped != 0 || len(result.Failures) != 0 {
		t.Fatalf("result %+v", result)
	}
	if !reflect.DeepEqual(store.ensured, []string{"FileZilla", "Clients"}) {
		t.Fatalf("folders ensured %v", store.ensured)
	}
	secrets := map[string]map[string]string{}
	folders := map[string]string{}
	for _, call := range store.imported {
		if call.connection.ID == "" {
			t.Fatalf("no identifier given by the store: %+v", call.connection)
		}
		secrets[call.connection.Name] = call.secrets
		folders[call.connection.Name] = call.connection.FolderID
	}
	if secrets["prod (2)"][domain.SecretPassword] != "s3cret" || secrets["acme"][domain.SecretPassword] != "s3cret" || len(secrets["vendor"]) != 0 {
		t.Fatalf("secrets %v", secrets)
	}
	if folders["prod (2)"] != "folder-FileZilla" || folders["acme"] != "folder-Clients" || folders["vendor"] != "folder-Clients" {
		t.Fatalf("folders %v", folders)
	}
	if !reflect.DeepEqual(publisher.events, []string{domain.EventConnectionsChanged}) {
		t.Fatalf("events %v", publisher.events)
	}
}

func TestImportCountsUnknownKeysAsSkipped(t *testing.T) {
	store := &fakeStore{refuse: "acme"}
	publisher := &recordingPublisher{}
	service := NewService(store, fileZillaHome(t), publisher)
	candidates, err := service.Preview(SourceFileZilla)
	if err != nil {
		t.Fatal(err)
	}
	keyOf := map[string]string{}
	for _, candidate := range candidates {
		keyOf[candidate.Connection.Name] = candidate.Key
	}

	result, err := service.Import(SourceFileZilla, "", []string{keyOf["acme"], "99:gone"})
	if err != nil {
		t.Fatal(err)
	}
	if result.Imported != 0 || result.Skipped != 1 || len(result.Failures) != 1 || !strings.HasPrefix(result.Failures[0], "acme") {
		t.Fatalf("result %+v", result)
	}
	if len(publisher.events) != 0 {
		t.Fatalf("an import that saved nothing published %v", publisher.events)
	}
}

func TestImportFileAndUnknownSource(t *testing.T) {
	home := t.TempDir()
	path := writeFile(t, home, "export.json", exportFixture)
	store := &fakeStore{}
	service := NewService(store, home, nil)
	candidates, err := service.PreviewFile(path)
	if err != nil || len(candidates) != 2 || candidates[0].Source != SourceFile {
		t.Fatalf("candidates %+v error %v", candidates, err)
	}
	result, err := service.Import(SourceFile, path, []string{candidates[0].Key, candidates[1].Key})
	if err != nil || result.Imported != 2 {
		t.Fatalf("result %+v error %v", result, err)
	}
	if !reflect.DeepEqual(store.ensured, []string{"Work"}) {
		t.Fatalf("folders ensured %v", store.ensured)
	}
	if _, err := service.Import(SourceFile, "", nil); err == nil {
		t.Fatal("a file source without a path was accepted")
	}
	if _, err := service.Preview("winscp"); err == nil {
		t.Fatal("an unknown source was accepted")
	}
}
