package instructor

import (
	"strings"

	"github.com/irai/fshub/panels/instructor/coach"
	"github.com/irai/fshub/panels/webscreen"
)

// speaker is this host's voice (voice_windows.go). A host without one is
// silent; a browser showing the panel can speak for it (Sounds).
type speaker interface {
	// Say speaks text after what is being said, or instead of it.
	Say(text string, as voice)
	// Hush stops speaking.
	Hush()
}

// voice is who is speaking.
type voice struct {
	atc bool // faster, as on the radio
	now bool // cuts off what is being said: a safety matter
}

// maxBehind is how many lines may wait to be spoken: older ones are no
// longer true.
const maxBehind = 4

// speak says the new lines of the instructor's feed. The student's own
// calls are not read out: they are the student's to make. The caller holds
// mu.
func (p *Panel) speak() { p.speakNew(p.coach.Snapshot()) }

func (p *Panel) speakNew(v coach.View) {
	n := v.Seq - p.spoken
	p.spoken = v.Seq
	if n <= 0 || !p.voice {
		return
	}
	var feed []coach.Event
	for _, e := range v.Feed[len(v.Feed)-min(n, len(v.Feed)):] {
		if e.Who != coach.WhoYou && e.Text != coach.AskPlan { // the screen asks for the plan
			feed = append(feed, e)
		}
	}
	for _, e := range feed[max(0, len(feed)-maxBehind):] {
		as := voice{atc: e.Who == coach.WhoATC, now: e.Kind == coach.KindMinimum}
		text := spoken(e.Text)
		if p.speaker != nil {
			p.speaker.Say(text, as)
		}
		p.soundNo++
		p.sounds = append(p.sounds, webscreen.Sound{Seq: p.soundNo, Text: text})
	}
	if n := len(p.sounds) - 20; n > 0 {
		p.sounds = append([]webscreen.Sound{}, p.sounds[n:]...)
	}
}

// spoken is a line as it is said: units in words.
func spoken(t string) string {
	return strings.NewReplacer(" ft/min", " feet per minute", " ft", " feet", " kt", " knots", " NM", " miles", "°", " degrees", "±", "plus or minus ").Replace(t)
}

// hush stops the voice.
func (p *Panel) hush() {
	if p.speaker != nil {
		p.speaker.Hush()
	}
}

// toggleVoice turns the voice on or off and keeps the choice. The caller
// holds mu.
func (p *Panel) toggleVoice() {
	p.voice = !p.voice
	v := "1"
	if !p.voice {
		v = "0"
		p.hush()
	}
	if p.store != nil {
		p.store.Set(voiceKey, v)
	}
}

// Sounds implements webscreen.Speaker: the lines after `after`, for a
// browser that shows the panel to speak.
func (p *Panel) Sounds(after int) (int, []webscreen.Sound) {
	p.mu.Lock()
	defer p.mu.Unlock()
	var out []webscreen.Sound
	for _, s := range p.sounds {
		if s.Seq > after {
			out = append(out, s)
		}
	}
	return p.soundNo, out
}
