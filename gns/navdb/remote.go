package navdb

import (
	"strings"
	"time"
)

// Finder looks an ident up in a larger database elsewhere: the gateway's
// copy of the simulator's navigation data. It returns the waypoints with that
// ident, or, when there are none, the first whose ident starts with it. It
// may block for a second or so; the database never calls it with its lock
// held.
type Finder func(ident string) ([]*Waypoint, error)

// Timing of a Finder's answers.
const (
	findKeep  = 30 * time.Second // an answer stands this long
	findRetry = 2 * time.Second  // and a failure this long
	findWait  = 1500 * time.Millisecond
	findMax   = 256 // idents remembered
)

// lookup is one ident asked of the Finder.
type lookup struct {
	done chan struct{}
	at   time.Time // when the answer came; done is closed after it is set
	err  error
}

// SetFinder sets where idents that this database lacks are looked up; nil
// for nowhere.
func (db *DB) SetFinder(f Finder) {
	db.mu.Lock()
	db.finder = f
	db.mu.Unlock()
}

// ask looks ident up with the Finder in the background, unless it has just
// been, and adds what it finds to the database. It returns nil when there is
// no Finder.
func (db *DB) ask(ident string) *lookup {
	ident = strings.ToUpper(strings.TrimSpace(ident))
	db.mu.Lock()
	defer db.mu.Unlock()
	if db.finder == nil || ident == "" {
		return nil
	}
	if l := db.asked[ident]; l != nil {
		select {
		case <-l.done:
			keep := findKeep
			if l.err != nil {
				keep = findRetry
			}
			if time.Since(l.at) < keep {
				return l
			}
		default:
			return l // on its way
		}
	}
	if db.asked == nil || len(db.asked) >= findMax {
		db.asked = map[string]*lookup{}
	}
	l := &lookup{done: make(chan struct{})}
	db.asked[ident] = l
	find := db.finder
	go func() {
		ws, err := find(ident)
		var apts, fixes []*Waypoint
		for _, w := range ws {
			if w.Kind == Airport {
				apts = append(apts, w)
			} else {
				fixes = append(fixes, w)
			}
		}
		db.AddPartial(apts)
		db.AddFixes(fixes)
		l.at, l.err = time.Now(), err
		close(l.done)
	}()
	return l
}

// askWait is ask, and waits for the answer.
func (db *DB) askWait(ident string) {
	l := db.ask(ident)
	if l == nil {
		return
	}
	select {
	case <-l.done:
	case <-time.After(findWait):
	}
}
