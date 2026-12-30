package discordgo

import (
	"errors"
	"sync"
	"testing"

	"github.com/gorilla/websocket"
)

// Two processes: the first one's session is handed to the second, which resumes
// it instead of identifying.
func TestResumeStateHandover(t *testing.T) {
	var mu sync.Mutex
	var packets []map[string]interface{}
	var fg *fakeGateway
	fg = newFakeGateway(t, func(p map[string]interface{}) interface{} {
		mu.Lock()
		packets = append(packets, p)
		mu.Unlock()
		if p["op"] == float64(6) {
			return map[string]interface{}{"op": 0, "s": 8, "t": "RESUMED", "d": map[string]interface{}{}}
		}
		return map[string]interface{}{"op": 0, "s": 7, "t": "READY", "d": map[string]interface{}{
			"v": 9, "session_id": "sess", "resume_gateway_url": fg.url(),
			"user": map[string]string{"id": "1"}, "application": map[string]string{"id": "1"},
		}}
	})
	defer fg.close()

	first := newTestSession(t, fg.url())
	if _, ok := first.ResumeState(); ok {
		t.Fatal("a session that was never opened has nothing to resume")
	}
	if err := openWithTimeout(t, first); err != nil {
		t.Fatal(err)
	}
	if err := first.SetResumeState(ResumeState{}); !errors.Is(err, ErrWSAlreadyOpen) {
		t.Fatalf("SetResumeState on an open session: %v", err)
	}
	if err := first.CloseWithCode(4000); err != nil {
		t.Fatal(err)
	}
	state, ok := first.ResumeState()
	if want := (ResumeState{SessionID: "sess", Sequence: 7, ResumeGatewayURL: fg.url()}); !ok || state != want {
		t.Fatalf("got %+v %v, want %+v", state, ok, want)
	}

	// The gateway is reached through the stored URL, not the one from REST.
	second := newTestSession(t, "ws://127.0.0.1:1")
	if err := second.SetResumeState(state); err != nil {
		t.Fatal(err)
	}
	if err := openWithTimeout(t, second); err != nil {
		t.Fatal(err)
	}
	defer second.CloseWithCode(websocket.CloseServiceRestart)

	mu.Lock()
	defer mu.Unlock()
	if len(packets) != 2 || packets[0]["op"] != float64(2) || packets[1]["op"] != float64(6) {
		t.Fatalf("want Identify then Resume, got %v", packets)
	}
	d := packets[1]["d"].(map[string]interface{})
	if d["session_id"] != "sess" || d["seq"] != float64(7) || d["token"] != "Bot test-token" {
		t.Fatalf("resume packet: %v", d)
	}
	if state, ok := second.ResumeState(); !ok || state.Sequence != 8 {
		t.Fatalf("sequence did not advance after the resume: %+v %v", state, ok)
	}
}

func TestSetResumeState(t *testing.T) {
	s := newTestSession(t, "")
	full := ResumeState{SessionID: "sess", Sequence: 7, ResumeGatewayURL: "wss://example.test"}
	if err := s.SetResumeState(full); err != nil {
		t.Fatal(err)
	}
	for _, partial := range []ResumeState{
		{Sequence: 7, ResumeGatewayURL: "wss://example.test"},
		{SessionID: "sess", ResumeGatewayURL: "wss://example.test"},
		{SessionID: "sess", Sequence: 7},
	} {
		if err := s.SetResumeState(partial); !errors.Is(err, ErrIncompleteResumeState) {
			t.Errorf("%+v: got %v", partial, err)
		}
		if got, ok := s.ResumeState(); !ok || got != full {
			t.Errorf("a refused state changed the session: %+v %v", got, ok)
		}
	}
	if err := s.SetResumeState(ResumeState{}); err != nil {
		t.Fatal(err)
	}
	if got, ok := s.ResumeState(); ok || s.sessionID != "" {
		t.Fatalf("the zero state must discard the session, got %+v", got)
	}
}

// Open holds the Session lock while it dispatches the first event: reading the
// state from a synchronous handler must not deadlock, nor race with READY.
func TestResumeStateFromSyncHandler(t *testing.T) {
	var fg *fakeGateway
	fg = newFakeGateway(t, func(map[string]interface{}) interface{} {
		return map[string]interface{}{"op": 0, "s": 1, "t": "READY", "d": map[string]interface{}{
			"session_id": "sess", "resume_gateway_url": fg.url(), "user": map[string]string{"id": "1"}, "application": map[string]string{"id": "1"},
		}}
	})
	defer fg.close()

	s := newTestSession(t, fg.url())
	s.SyncEvents = true
	var got ResumeState
	s.AddHandler(func(s *Session, _ *Ready) { got, _ = s.ResumeState() })
	if err := openWithTimeout(t, s); err != nil {
		t.Fatal(err)
	}
	defer s.CloseWithCode(4000)
	if got.SessionID != "sess" || got.Sequence != 1 {
		t.Fatalf("got %+v", got)
	}
}

func TestResumeStateConcurrentWithReady(t *testing.T) {
	s := newTestSession(t, "")
	done := make(chan struct{})
	go func() {
		defer close(done)
		for i := 0; i < 100; i++ {
			s.onReady(&Ready{SessionID: "sess", ResumeGatewayURL: "wss://example.test"})
		}
	}()
	for i := 0; i < 100; i++ {
		s.ResumeState()
	}
	<-done
}

// A refused session is gone by the time Disconnect handlers run.
func TestInvalidSessionClearedBeforeDisconnect(t *testing.T) {
	for _, tt := range []struct {
		data string
		kept bool
	}{{"false", false}, {"true", true}} {
		s := newTestSession(t, "")
		s.SyncEvents = true
		s.ShouldReconnectOnError = false
		if err := s.SetResumeState(ResumeState{SessionID: "sess", Sequence: 7, ResumeGatewayURL: "wss://example.test"}); err != nil {
			t.Fatal(err)
		}
		called, kept := false, false
		s.AddHandler(func(s *Session, _ *Disconnect) { called = true; _, kept = s.ResumeState() })
		if err := s.dispatchEvent(&Event{Operation: 9, RawData: []byte(tt.data)}); err != nil {
			t.Fatal(err)
		}
		if !called || kept != tt.kept {
			t.Errorf("d=%s: disconnect handler called=%v, session offered=%v", tt.data, called, kept)
		}
	}
}

func TestVoiceStateUpdateWithoutUser(t *testing.T) {
	s := newTestSession(t, "")
	s.VoiceConnections = map[string]*VoiceConnection{"g": {}}
	s.onVoiceStateUpdate(&VoiceStateUpdate{VoiceState: &VoiceState{GuildID: "g", ChannelID: "c", UserID: "1"}})
}
