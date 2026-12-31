package session

// Provider discovers and manages sessions for one coding-agent tool.
// It is the only extension point for supporting tools beyond Claude Code.
type Provider interface {
	// List returns every session this provider can find.
	List() ([]Session, error)
	// ResumeArgv returns the argv that resumes this session as a new process.
	// If fork is true, the returned argv starts a new session ID instead of
	// reusing the original. If name is non-empty and fork is true, the argv
	// also names the forked session; name is ignored for plain resumes.
	ResumeArgv(s Session, fork bool, name string) []string
	// Delete removes the session's on-disk file (expected to move it to a
	// trash location, not destroy it outright).
	Delete(s Session) error
	// Restore reverses a prior Delete, returning the session as it now
	// exists (which may differ from the pre-delete Session — e.g. a new
	// provider-assigned ID). Callers must use the returned Session, not
	// the one they passed to Delete.
	Restore(s Session) (Session, error)
	// NewArgv returns the argv to launch a brand-new session. An empty
	// prompt starts an empty interactive session; a non-empty prompt
	// seeds it as the opening message.
	NewArgv(prompt string) []string
}
