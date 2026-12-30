package discordgo

import (
	"errors"
	"sync/atomic"
)

// ErrIncompleteResumeState is returned by SetResumeState when only some of the
// fields of a ResumeState are set. Discord needs all of them to resume.
var ErrIncompleteResumeState = errors.New("resume state needs a session ID, a sequence and a resume gateway URL")

// ResumeState is what Discord needs, besides the bot token, to resume a gateway
// session. It can be stored when a process stops and given to the Session of
// its successor, which then receives the events missed in between.
//
// The session ID lets anyone who also has the bot token take over the session:
// do not log it in full.
type ResumeState struct {
	SessionID        string `json:"session_id"`
	Sequence         int64  `json:"seq"`
	ResumeGatewayURL string `json:"resume_gateway_url"`
}

func (r ResumeState) complete() bool {
	return r.SessionID != "" && r.Sequence > 0 && r.ResumeGatewayURL != ""
}

// ResumeState returns the state of the current gateway session. ok is false
// when there is no session to resume. It may be called from event handlers.
//
// To hand a session over, first close it with CloseWithCode and a code other
// than 1000 and 1001, which make Discord end the session (so do not use Close),
// then read the state. The sequence is that of the last event received, whose
// handlers may still be running, with SyncEvents too: wait for them before
// handing over, or an event they do not finish is lost.
func (s *Session) ResumeState() (state ResumeState, ok bool) {
	state = s.loadResumeState()
	if !state.complete() {
		return ResumeState{}, false
	}
	return state, true
}

// SetResumeState makes the next Open resume the given session instead of
// identifying. The zero ResumeState discards the current session, so that the
// next Open identifies. Call it on a closed Session, not from event handlers.
//
// Open sends the bot token to ResumeGatewayURL, so only pass a state from
// storage you trust, or check the host first.
//
// The shard ID, the shard count, the intents and the application must be those
// the session was started with; a Resume does not carry them. No READY follows
// a successful Resume: State.User and State.Application stay unset, so set
// State.User yourself if you need it, as voice connections do. The guilds are
// not sent again either, so in a new process State has no guilds, channels,
// roles or members until events or REST calls fill them in.
//
// When Discord refuses the session, Open returns an error. Clear the state with
// the zero ResumeState before calling Open again: only a non-resumable Op 9
// clears it by itself.
func (s *Session) SetResumeState(state ResumeState) error {
	if state != (ResumeState{}) && !state.complete() {
		return ErrIncompleteResumeState
	}

	s.Lock()
	defer s.Unlock()

	if s.wsConn != nil {
		return ErrWSAlreadyOpen
	}
	s.storeResumeState(state)
	return nil
}

// loadResumeState returns the fields as they are, possibly incomplete.
func (s *Session) loadResumeState() ResumeState {
	s.resumeMutex.Lock()
	defer s.resumeMutex.Unlock()
	return ResumeState{
		SessionID:        s.sessionID,
		Sequence:         atomic.LoadInt64(s.sequence),
		ResumeGatewayURL: s.resumeGatewayURL,
	}
}

func (s *Session) storeResumeState(state ResumeState) {
	s.resumeMutex.Lock()
	defer s.resumeMutex.Unlock()
	s.sessionID = state.SessionID
	s.resumeGatewayURL = state.ResumeGatewayURL
	atomic.StoreInt64(s.sequence, state.Sequence)
}
