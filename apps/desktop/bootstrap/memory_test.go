package bootstrap

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"arion.local/core/application"
	"arion.local/core/contracts"
	"arion.local/core/domain"
	"arion.local/core/domain/ports"
	"arion.local/desktop/ui/shared/runtime"
)

type memoryTestKeys map[string]string

func (k memoryTestKeys) Get(id string) (string, error) { return k[id], nil }
func (k memoryTestKeys) Put(id, value string) error    { k[id] = value; return nil }
func (k memoryTestKeys) Delete(id string) error        { delete(k, id); return nil }

type memoryTestStore struct {
	memoryStore
	appendEvidence chan domain.Evidence
	dropped        chan ports.MemoryTarget
	deleted        chan struct{}
	due            chan ports.MemoryOutboxQuery
	resumed        chan ports.MemoryTarget
}

func (s memoryTestStore) Append(_ context.Context, records []domain.Evidence, _ []ports.MemoryTarget) (int, error) {
	for _, record := range records {
		s.appendEvidence <- record
	}
	return len(records), nil
}

func (s memoryTestStore) DropTarget(_ context.Context, t ports.MemoryTarget) error {
	s.dropped <- t
	return nil
}

func (s memoryTestStore) SourceCounts(context.Context) (map[domain.EvidenceSourceKind]int, error) {
	return nil, nil
}

func (s memoryTestStore) DeliveryCounts(context.Context, ports.MemoryTarget, []domain.EvidenceSourceKind) (int, int, error) {
	return 0, 0, nil
}

func (s memoryTestStore) DeleteAll(context.Context) error {
	s.deleted <- struct{}{}
	return nil
}

func (s memoryTestStore) Due(_ context.Context, query ports.MemoryOutboxQuery) ([]ports.MemoryOutboxEntry, error) {
	s.due <- query
	return nil, nil
}

func (s memoryTestStore) ResumeTarget(_ context.Context, target ports.MemoryTarget) error {
	s.resumed <- target
	return nil
}

type memoryTestGateway struct {
	ports.MemoryGateway
	health func(context.Context, ports.MemoryTarget) error
	delete error
}

func (g memoryTestGateway) Health(ctx context.Context, target ports.MemoryTarget) error {
	return g.health(ctx, target)
}

func (memoryTestGateway) Capabilities(context.Context, ports.MemoryTarget) (ports.MemoryGatewayCapabilities, error) {
	return ports.MemoryGatewayCapabilities{MaxCaptureBatch: 1}, nil
}

func (g memoryTestGateway) Delete(context.Context, ports.MemoryTarget) error { return g.delete }

func newMemoryTestApp(t *testing.T) (*App, memoryTestStore, memoryTestKeys) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	store := memoryTestStore{
		appendEvidence: make(chan domain.Evidence, 4), dropped: make(chan ports.MemoryTarget, 4),
		deleted: make(chan struct{}, 1), due: make(chan ports.MemoryOutboxQuery, 4), resumed: make(chan ports.MemoryTarget, 1),
	}
	keys := memoryTestKeys{}
	m := &memoryPortal{
		ctx: ctx, stop: cancel, store: store, keys: keys, targets: make(map[string]*memoryTarget),
		verifications: make(map[string]context.CancelFunc), gateways: make(memoryGateways),
		delivery: make(map[domain.MemoryOutboundTarget]*application.DeliveryService),
		capture:  application.NewCaptureService(store, memoryClock{}),
		agents:   make(map[application.AgentClient]*memoryAgent),
	}
	for _, kind := range runtime.MemoryTargets {
		m.targets[kind] = &memoryTarget{status: runtime.MemoryTarget{ID: kind, Phase: runtime.MemoryDisconnected}}
	}
	for _, client := range application.AgentClients {
		m.agents[client] = &memoryAgent{}
	}
	a := &App{portal: m, queueReady: make(chan struct{}, 1)}
	a.state.Preferences.Memory = application.MemoryPreferences{Enabled: true, Sources: application.MemorySources}
	a.prefs = a.state.Preferences
	a.resetMemoryCapture()
	a.resetMemoryProcessing()
	return a, store, keys
}

func pumpMemoryTest(t *testing.T, a *App, done func() bool) {
	t.Helper()
	timeout := time.After(2 * time.Second)
	for !done() {
		select {
		case <-timeout:
			t.Fatal("memory projection did not settle")
		case <-a.queueReady:
			a.queueMu.Lock()
			queue := a.queue
			a.queue = nil
			a.queueMu.Unlock()
			for _, f := range queue {
				f()
			}
		}
	}
}

func TestMemoryMPTA07AndA08ConnectConsentAndDisconnect(t *testing.T) {
	a, store, keys := newMemoryTestApp(t)
	actions := actions{a}
	kind := domain.MemoryTargetNowledge
	id := string(kind)
	health := make(chan error)
	g := memoryTestGateway{health: func(ctx context.Context, target ports.MemoryTarget) error {
		conn, err := a.portal.resolve(ctx, target)
		if err != nil || conn.Token != "synthetic-key" {
			return ports.MemoryCodeRejected
		}
		return <-health
	}}
	a.portal.gateways[kind] = g
	a.portal.delivery[kind] = application.NewDeliveryService(store, g, memoryClock{})

	for _, tc := range []struct{ url, code string }{
		{"not a URL", runtime.MemoryCodeAddress},
		{"https://example.test", runtime.MemoryCodeRemote},
	} {
		actions.ConnectMemoryTarget(id, tc.url, "synthetic-key", false)
		pumpMemoryTest(t, a, func() bool { return a.state.Memory.Target(id).Failure == tc.code })
		if len(keys) != 0 {
			t.Fatal("rejected address saved credentials")
		}
	}
	actions.ConnectMemoryTarget(id, "http://localhost:3000", "synthetic-key", false)
	if a.state.Memory.Target(id).Phase != runtime.MemoryVerifying || len(keys) != 0 {
		t.Fatal("connection was stored before health")
	}
	health <- ports.MemoryCodeRejected
	pumpMemoryTest(t, a, func() bool { return a.state.Memory.Target(id).Failure == runtime.MemoryCodeRejected })
	<-store.dropped
	if len(keys) != 0 {
		t.Fatal("failed health persisted a key")
	}
	actions.ConnectMemoryTarget(id, "http://localhost:3000", "synthetic-key", false)
	health <- nil
	pumpMemoryTest(t, a, func() bool { return a.state.Memory.Target(id).Phase == runtime.MemoryConnected })
	var saved memoryCredentials
	if err := json.Unmarshal([]byte(keys[memoryAccount(id)]), &saved); err != nil || saved.Key != "synthetic-key" || len(saved.Sources) != 0 {
		t.Fatal("unexpected persisted target")
	}
	projected, err := json.Marshal(a.state.Memory)
	if err != nil || strings.Contains(string(projected), saved.Key) {
		t.Fatal("projection exposed the key")
	}
	pumpMemoryTest(t, a, func() bool { return !a.portal.targets[id].delivering })
	if len(store.due) != 0 {
		t.Fatal("delivery checked the outbox before a source was allowed")
	}
	actions.SetMemoryTargetSources(id, []runtime.MemorySource{runtime.MemorySourceSelection})
	pumpMemoryTest(t, a, func() bool { return len(store.due) != 0 && !a.portal.targets[id].delivering })
	if query := <-store.due; !reflect.DeepEqual(query.Sources, []domain.EvidenceSourceKind{domain.EvidenceSelection}) {
		t.Fatalf("unexpected outbound permission %v", query.Sources)
	}
	actions.RetryMemoryTarget(id)
	health <- nil
	pumpMemoryTest(t, a, func() bool { return len(store.resumed) != 0 && !a.portal.targets[id].busy })
	if target := <-store.resumed; target.ID != saved.ID {
		t.Fatal("retry resumed the wrong connection")
	}
	actions.DisconnectMemoryTarget(id)
	pumpMemoryTest(t, a, func() bool { return a.state.Memory.Target(id).Phase == runtime.MemoryDisconnected })
	if len(keys) != 0 || (<-store.dropped).ID != saved.ID {
		t.Fatal("disconnect did not remove the credential and its outbox")
	}
}

func TestMemoryMPTA01AndA02CaptureConsent(t *testing.T) {
	a, store, _ := newMemoryTestApp(t)
	snapshot := contracts.TargetSnapshot{Application: "test.editor", ApplicationName: "Example Editor"}
	a.memoryDictationCommitted(snapshot, "example commit")
	pumpMemoryTest(t, a, func() bool {
		return len(store.appendEvidence) > 0 && len(a.state.Memory.Sources) != 0 && !a.portal.counting
	})
	if got := <-store.appendEvidence; got.SourceKind != domain.EvidenceDictation || got.AppID != snapshot.Application {
		t.Fatal("dictation evidence did not keep its captured target")
	}
	epoch := a.portal.clipboardEpoch
	a.memoryClipboardRecorded(domain.ClipTextPayload("example copy"), time.Now(), snapshot, true, epoch)
	if len(store.appendEvidence) != 0 {
		t.Fatal("clipboard history was off")
	}
	a.state.Preferences.Memory.Enabled = false
	a.prefs = a.state.Preferences
	a.resetMemoryCapture()
	a.memoryDictationCommitted(snapshot, "portal disabled")
	a.queueMu.Lock()
	queued := len(a.queue)
	a.queueMu.Unlock()
	if queued != 0 {
		t.Fatal("master switch did not gate dictation callback")
	}
}

func TestMemoryMPTA02SelectionSecureAndMPTA05Delete(t *testing.T) {
	a, store, _ := newMemoryTestApp(t)
	a.state.Preferences.Selection.Enabled = true
	a.prefs = a.state.Preferences
	a.platform = &selectionPlatform{text: "example selection", secure: true}
	a.selectionOK = true
	a.selectionOffer = application.SelectionOffer{Text: "example selection"}
	if err := (actions{a}).SaveSelectionToMemory(); domain.CodeOf(err) != domain.CodeSecureFieldBlocked {
		t.Fatalf("secure selection returned %v", err)
	}
	if len(store.appendEvidence) != 0 {
		t.Fatal("secure selection reached storage")
	}
	a.platform.(*selectionPlatform).secure = false
	if err := (actions{a}).SaveSelectionToMemory(); err != nil {
		t.Fatal(err)
	}
	if _, present := a.currentSelection(); present {
		t.Fatal("save left the selection offer active")
	}
	pumpMemoryTest(t, a, func() bool { return len(store.appendEvidence) != 0 })
	if record := <-store.appendEvidence; record.SourceKind != domain.EvidenceSelection {
		t.Fatal("selection was stored under the wrong source")
	}
	want := map[string]runtime.MemoryDeletion{
		runtime.MemoryTargetPowerContext: runtime.MemoryDeletionUnsupported,
		runtime.MemoryTargetNowledge:     runtime.MemoryDeletionFailed,
	}
	for _, kind := range runtime.MemoryTargets {
		a.portal.targets[kind].credentials = memoryCredentials{ID: kind}
	}
	a.portal.gateways[domain.MemoryTargetPowerContext] = memoryTestGateway{delete: ports.MemoryCodeUnsupported}
	a.portal.gateways[domain.MemoryTargetNowledge] = memoryTestGateway{delete: errors.New("external failure")}
	(actions{a}).DeleteMemory(true)
	pumpMemoryTest(t, a, func() bool { return !a.state.Memory.Store.Deleting })
	if len(store.deleted) != 1 {
		t.Fatal("local delete did not run")
	}
	got := map[string]runtime.MemoryDeletion{}
	for _, target := range a.state.Memory.Targets {
		got[target.ID] = target.Deletion
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("deletion results = %v", got)
	}
}

func TestMemorySlowHealthDoesNotBlockOtherDelivery(t *testing.T) {
	a, store, _ := newMemoryTestApp(t)
	release := make(chan struct{})
	defer close(release)
	for _, id := range runtime.MemoryTargets {
		kind := domain.MemoryOutboundTarget(id)
		target := a.portal.targets[id]
		target.credentials = memoryCredentials{ID: id, BaseURL: "http://localhost:3000", Sources: []runtime.MemorySource{runtime.MemorySourceSelection}}
		target.checkHealth = true
		gateway := memoryTestGateway{health: func(ctx context.Context, _ ports.MemoryTarget) error {
			if kind == domain.MemoryTargetPowerContext {
				select {
				case <-release:
					return ports.MemoryCodeUnreachable
				case <-ctx.Done():
					return ctx.Err()
				}
			}
			return nil
		}}
		a.portal.gateways[kind] = gateway
		a.portal.delivery[kind] = application.NewDeliveryService(store, gateway, memoryClock{})
	}
	a.scheduleMemoryDelivery()
	a.scheduleMemoryDelivery()
	pumpMemoryTest(t, a, func() bool { return !a.portal.targets[runtime.MemoryTargetNowledge].delivering })
	if !a.portal.targets[runtime.MemoryTargetPowerContext].delivering || len(store.due) != 1 || (<-store.due).Target.Kind != domain.MemoryTargetNowledge {
		t.Fatal("blocked gateway delayed or duplicated the healthy target")
	}
}
