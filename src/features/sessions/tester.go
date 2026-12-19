package sessions

import (
	"context"
	"fmt"
	"strings"
	"time"

	"shuttle/src/domain"
	"shuttle/src/features/connections"
	"shuttle/src/features/remote"
	"shuttle/src/shared/failures"
)

// testFileName is the small file a test writes and removes to check that
// the start folder is writable.
const testFileName = ".shuttle-write-test"

// Test opens a connection with unsaved settings and reports what it found:
// time to connect, server banner, host key, whether the start folder exists
// and is writable. For S3: identity, bucket, list and write.
//
//wails:ignore
func (service *Service) Test(ctx context.Context, connection domain.Connection, typed map[string]string) connections.TestResult {
	started := service.now()
	checks := []connections.TestCheck{}
	saved := connection.ID != ""
	trust := &sharedTrust{secrets: newSessionSecrets(connection.ID, false, nil, typed), accepted: newAcceptedKeys()}
	if saved {
		trust.accepted = service.sharedTrustOf(connection.ID).accepted
	}
	probe := &live{connection: connection, secrets: trust.secrets, accepted: trust.accepted, cache: newListingCache()}
	probe.session.ID = "test-" + domain.NewIdentifier()
	probe.log = newSessionLog(probe.session.ID, nil, nil)
	environment := service.environmentFor(probe, false)

	fileSystem, err := service.dependencies.Dialer.Dial(ctx, connection, environment)
	elapsed := service.now().Sub(started)
	if err != nil {
		checks = append(checks, connections.TestCheck{Label: "Connect", Status: "failed", Detail: failures.MessageOf(err)})
		return result(checks, elapsed)
	}
	defer fileSystem.Close()
	info := fileSystem.Info()
	checks = append(checks, connections.TestCheck{Label: "Connect", Status: "passed", Detail: fmt.Sprintf("Connected in %d ms", elapsed.Milliseconds())})
	if info.Security != "" {
		status := "passed"
		if info.Insecure {
			status = "warning"
		}
		checks = append(checks, connections.TestCheck{Label: "Security", Status: status, Detail: firstNonEmpty(info.SecurityDetail, info.Security)})
	}
	if info.Banner != "" {
		checks = append(checks, connections.TestCheck{Label: "Server", Status: "passed", Detail: strings.TrimSpace(info.Banner)})
	}
	if connection.Protocol == domain.ProtocolS3 && info.User != "" {
		checks = append(checks, connections.TestCheck{Label: "Identity", Status: "passed", Detail: info.User})
	}
	folder := firstNonEmpty(connection.RemoteStartPath, info.HomePath, "/")
	checks = append(checks, checkFolder(ctx, fileSystem, folder, connection)...)
	return result(checks, service.now().Sub(started))
}

func checkFolder(ctx context.Context, fileSystem remote.FileSystem, folder string, connection domain.Connection) []connections.TestCheck {
	label := "Start folder"
	if connection.Protocol == domain.ProtocolS3 {
		label = "Bucket"
		if connection.S3 == nil || connection.S3.Bucket == "" {
			label = "Buckets"
		}
	}
	listing, err := fileSystem.List(ctx, folder, "")
	if err != nil {
		return []connections.TestCheck{{Label: label, Status: "failed", Detail: failures.MessageOf(err)}}
	}
	checks := []connections.TestCheck{{Label: label, Status: "passed", Detail: fmt.Sprintf("%s is readable (%d items)", folder, len(listing.Entries))}}
	if fileSystem.Capabilities().Buckets && folder == "/" {
		return checks
	}
	testPath := remote.Join(folder, testFileName)
	writer, err := fileSystem.OpenWrite(ctx, testPath, 0, remote.WriteOptions{Size: 0, ModifiedAt: time.Now()})
	if err == nil {
		_, err = writer.Commit(ctx)
	}
	if err != nil {
		return append(checks, connections.TestCheck{Label: "Write", Status: "warning", Detail: "Cannot write here: " + failures.MessageOf(err)})
	}
	if err := fileSystem.Remove(ctx, testPath); err != nil {
		return append(checks, connections.TestCheck{Label: "Write", Status: "warning", Detail: "Wrote a test file but could not remove " + testPath})
	}
	return append(checks, connections.TestCheck{Label: "Write", Status: "passed", Detail: "Uploads are allowed"})
}

func result(checks []connections.TestCheck, elapsed time.Duration) connections.TestResult {
	level := "success"
	summary := "Everything works"
	for _, check := range checks {
		switch check.Status {
		case "failed":
			level, summary = "error", check.Label+": "+check.Detail
		case "warning":
			if level == "success" {
				level, summary = "warning", check.Detail
			}
		}
		if level == "error" {
			break
		}
	}
	return connections.TestResult{Level: level, Summary: summary, Checks: checks, DurationMilliseconds: elapsed.Milliseconds()}
}
