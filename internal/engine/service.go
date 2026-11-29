package engine

// QuoteService is the UI-facing API of the engine. It is registered with
// Wails instead of *Engine so lifecycle methods (Start, Stop, Notify) are not
// callable from the frontend.
type QuoteService struct{ e *Engine }

func NewQuoteService(e *Engine) *QuoteService { return &QuoteService{e: e} }

// Snapshot returns current quotes, valuations, and engine status.
func (s *QuoteService) Snapshot() Snapshot { return s.e.Snapshot() }

// Refresh fetches fresh quotes now instead of waiting for the next poll.
func (s *QuoteService) Refresh() { s.e.Refresh() }
