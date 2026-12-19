package dragout

import (
	"context"
	"sync"
	"testing"

	"shuttle/src/domain"
	"shuttle/src/shared/failures"
)

type recordingDownloader struct {
	mutex sync.Mutex
	calls []string
}

func (downloader *recordingDownloader) DownloadInto(_ context.Context, sessionID string, remotePath string, isFolder bool, folder string) error {
	downloader.mutex.Lock()
	defer downloader.mutex.Unlock()
	kind := "file"
	if isFolder {
		kind = "folder"
	}
	downloader.calls = append(downloader.calls, sessionID+" "+remotePath+" "+kind+" "+folder)
	return nil
}

type recordingPublisher struct {
	events []domain.DragOutEvent
	names  []string
}

func (publisher *recordingPublisher) Publish(name string, payload any) {
	publisher.names = append(publisher.names, name)
	publisher.events = append(publisher.events, payload.(domain.DragOutEvent))
}

func newTestService() (*Service, *recordingDownloader, *recordingPublisher) {
	downloader, publisher := &recordingDownloader{}, &recordingPublisher{}
	return NewService(Dependencies{Downloader: downloader, Publisher: publisher}), downloader, publisher
}

func remember(service *Service, request StartRequest) {
	service.mutex.Lock()
	service.drags[request.DragID] = request
	service.mutex.Unlock()
}

func TestStartRefusesEmptyDragsAndNeedsAWindow(t *testing.T) {
	service, _, _ := newTestService()
	if _, err := service.Start(StartRequest{DragID: "d"}); nativeSupported && !failures.Is(err, failures.KindInvalidInput) {
		t.Fatalf("an empty drag gave %v", err)
	}
	if _, err := service.Start(StartRequest{DragID: "d", Remote: true, Items: []Item{{Path: "/a"}}}); nativeSupported && !failures.Is(err, failures.KindInvalidInput) {
		t.Fatalf("a remote drag without a session gave %v", err)
	}
	started, err := service.Start(StartRequest{DragID: "d", Items: []Item{{Path: "/a"}}})
	if started || err != nil {
		t.Fatalf("without a window the drag started (%v, %v)", started, err)
	}
	if _, found := service.drag("d"); found {
		t.Fatal("a drag that did not start is still known")
	}
}

func TestPromisesDownloadIntoTheChosenFolder(t *testing.T) {
	service, downloader, _ := newTestService()
	remember(service, StartRequest{DragID: "d", SessionID: "s", Remote: true, Items: []Item{{Path: "/data/reports", IsFolder: true}, {Path: "/data/a.csv"}}})
	service.ended("d", 0, 0, false, true, false)
	if err := service.writePromise("d", "/data/reports", "/Users/me/Desktop", true); err != nil {
		t.Fatal(err)
	}
	if err := service.writePromise("d", "/data/a.csv", "/Users/me/Desktop", false); err != nil {
		t.Fatal(err)
	}
	expected := []string{"s /data/reports folder /Users/me/Desktop", "s /data/a.csv file /Users/me/Desktop"}
	if len(downloader.calls) != 2 || downloader.calls[0] != expected[0] || downloader.calls[1] != expected[1] {
		t.Fatalf("downloads %v", downloader.calls)
	}
	if err := service.writePromise("d", "/etc/passwd", "/tmp", false); !failures.Is(err, failures.KindInvalidInput) {
		t.Fatalf("a path that was not dragged gave %v", err)
	}
}

func TestEndedTellsThePageAndForgetsWhatNeedsNoPromise(t *testing.T) {
	service, _, publisher := newTestService()
	remember(service, StartRequest{DragID: "local", Items: []Item{{Path: "/a"}}})
	remember(service, StartRequest{DragID: "inside", SessionID: "s", Remote: true, Items: []Item{{Path: "/a"}}})
	remember(service, StartRequest{DragID: "canceled", SessionID: "s", Remote: true, Items: []Item{{Path: "/a"}}})
	service.ended("local", 1, 2, false, true, false)
	service.ended("inside", 10, 20, true, false, true)
	service.ended("canceled", 0, 0, false, false, false)
	for _, identifier := range []string{"local", "inside", "canceled"} {
		if _, found := service.drag(identifier); found {
			t.Errorf("%s is still known", identifier)
		}
	}
	dropped := publisher.events[1]
	if publisher.names[1] != domain.EventDragOutEnded || !dropped.Dropped || !dropped.Copy || dropped.X != 10 || dropped.Y != 20 {
		t.Fatalf("ended event %+v", dropped)
	}
	if err := service.writePromise("canceled", "/a", "/tmp", false); !failures.Is(err, failures.KindNotFound) {
		t.Fatalf("a forgotten drag gave %v", err)
	}
}

func TestMovedTellsThePage(t *testing.T) {
	service, _, publisher := newTestService()
	service.moved("d", 3, 4, true)
	if publisher.names[0] != domain.EventDragOutMoved || publisher.events[0] != (domain.DragOutEvent{DragID: "d", X: 3, Y: 4, Inside: true}) {
		t.Fatalf("moved event %v %+v", publisher.names, publisher.events)
	}
}

func TestNameOf(t *testing.T) {
	for item, expected := range map[Item]string{
		{Path: "/data/a.csv"}:                "a.csv",
		{Path: "/data/reports/"}:             "reports",
		{Path: "/data/x", Name: "shown.txt"}: "shown.txt",
		{Path: "bucket"}:                     "bucket",
	} {
		if got := nameOf(item); got != expected {
			t.Errorf("%+v gave %q, expected %q", item, got, expected)
		}
	}
}
