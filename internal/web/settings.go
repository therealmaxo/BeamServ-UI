package web

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/therealmaxo/BeamServ-UI/internal/form"
	"github.com/therealmaxo/BeamServ-UI/internal/i18n"
	"github.com/therealmaxo/BeamServ-UI/internal/notify"
	"github.com/therealmaxo/BeamServ-UI/internal/store"
	"github.com/therealmaxo/BeamServ-UI/internal/update"
)

// Names of the values in the settings of the website.
const (
	settingTitle    = "title"
	settingLanguage = "language" // of notifications
	settingRate     = "download_rate"
)

func (s *Site) title() string {
	title := s.config.Title
	s.db.Get(settingTitle, &title)
	return title
}

func (s *Site) downloadRate() (megabytesPerSecond float64) {
	s.db.Get(settingRate, &megabytesPerSecond)
	return megabytesPerSecond
}

// Look is how notifications present themselves.
func Look(db *store.Site, origin string) notify.Look {
	look := notify.Look{Language: i18n.English, Link: origin}
	db.Get(settingTitle, &look.Title)
	db.Get(settingLanguage, &look.Language)
	return look
}

func (s *Site) showSite(r *request) (any, error) {
	return map[string]any{
		"title": s.title(), "language": Look(s.db, "").Language, "rate": s.downloadRate(),
		"update": s.updates.Status(), "repository": update.Repository,
	}, nil
}

func (s *Site) saveSite(r *request) (any, error) {
	var input struct {
		Title, Language, Updates *string
		Rate                     *float64
	}
	if err := r.read(&input); err != nil {
		return nil, err
	}
	if input.Title != nil {
		title, err := cleanText(*input.Title, 60)
		if err != nil {
			return nil, err
		}
		if err := s.db.Set(settingTitle, title); err != nil {
			return nil, err
		}
		s.audit(r.user.Name, "Website name", title, true)
	}
	if input.Language != nil {
		if !i18n.Known(*input.Language) {
			return nil, invalid("Invalid value")
		}
		if err := s.db.Set(settingLanguage, *input.Language); err != nil {
			return nil, err
		}
	}
	if input.Rate != nil {
		if _, err := number(0, 10000)(*input.Rate); err != nil {
			return nil, err
		}
		if err := s.db.Set(settingRate, *input.Rate); err != nil {
			return nil, err
		}
		s.throttle.set(*input.Rate)
	}
	if input.Updates != nil {
		if _, err := oneOf(update.Tell, update.Auto, update.Off)(*input.Updates); err != nil {
			return nil, err
		}
		if err := s.db.Set(update.Setting, *input.Updates); err != nil {
			return nil, err
		}
	}
	return nil, nil
}

func (s *Site) checkUpdate(r *request) (any, error) {
	s.updates.Check(r.Context())
	return s.updates.Status(), nil
}

func (s *Site) installUpdate(r *request) (any, error) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 10*time.Minute)
	defer cancel()
	s.audit(r.user.Name, "Update started", s.updates.Status().Latest, true)
	if err := s.updates.Install(ctx); err != nil {
		return nil, refusal{502, err.Error()}
	}
	return nil, nil
}

// ---------------------------------------------------------------- Notification channels

type channelView struct {
	ID       int64       `json:"id"`
	Kind     string      `json:"kind"`
	Name     string      `json:"name"`
	Enabled  bool        `json:"enabled"`
	Events   []string    `json:"events"`
	Servers  []string    `json:"servers"`
	SentAt   int64       `json:"sentAt"`
	Error    string      `json:"error"`
	Settings form.Values `json:"settings"`
	Secrets  []string    `json:"secrets"` // keys of passwords that are set
}

func (s *Site) listChannels(r *request) (any, error) {
	channels, err := s.db.Channels()
	if err != nil {
		return nil, err
	}
	views := []channelView{}
	for _, c := range channels {
		kind, _ := notify.Kind(c.Kind)
		open, secret := form.Public(kind.Fields, c.Settings)
		views = append(views, channelView{c.ID, c.Kind, c.Name, c.Enabled, c.Events, c.Servers, c.SentAt, c.Error, open, secret})
	}
	return map[string]any{"channels": views, "kinds": notify.Kinds(), "events": notify.Events}, nil
}

type channelInput struct {
	ID       int64
	Kind     string
	Name     string
	Enabled  bool
	Events   []string
	Servers  []string
	Settings form.Values
}

// readChannel checks the input. Passwords that are left empty keep their old value.
func (s *Site) readChannel(r *request) (c store.Channel, err error) {
	var input channelInput
	if err := r.read(&input); err != nil {
		return c, err
	}
	c = store.Channel{Kind: input.Kind}
	if input.ID != 0 {
		old, err := s.db.Channel(input.ID)
		if err != nil {
			return c, err
		}
		if old == nil {
			return c, errNotFound
		}
		c = *old
	}
	kind, ok := notify.Kind(c.Kind)
	if !ok {
		return c, invalid("Invalid value")
	}
	if c.Settings, err = mergeSettings(kind, input.Settings, c.Settings); err != nil {
		return c, err
	}
	if c.Name, err = nameOr(input.Name, kind.Name); err != nil {
		return c, err
	}
	c.Enabled, c.Events, c.Servers = input.Enabled, []string{}, []string{}
	for _, e := range notify.Events {
		if slices.Contains(input.Events, string(e.ID)) {
			c.Events = append(c.Events, string(e.ID))
		}
	}
	for _, server := range s.everyServer() {
		if slices.Contains(input.Servers, server.ID) {
			c.Servers = append(c.Servers, server.ID)
		}
	}
	return c, nil
}

func mergeSettings(kind form.Kind, input, old form.Values) (form.Values, error) {
	merged, err := form.Merge(kind.Fields, input, old)
	var wrong form.Error
	if errors.As(err, &wrong) {
		return nil, invalid(wrong.Error())
	}
	return merged, err
}

func nameOr(name, fallback string) (string, error) {
	name, err := cleanText(name, 40)
	if name == "" {
		name = fallback
	}
	return name, err
}

func (s *Site) saveChannel(r *request) (any, error) {
	c, err := s.readChannel(r)
	if err != nil {
		return nil, err
	}
	if err := s.db.SaveChannel(c); err != nil {
		return nil, err
	}
	s.audit(r.user.Name, "Notifications changed", c.Name, true)
	return nil, nil
}

func (s *Site) testChannel(r *request) (any, error) {
	c, err := s.readChannel(r)
	if err != nil {
		return nil, err
	}
	if err := s.center.Test(r.Context(), c.Kind, c.Settings); err != nil {
		return nil, refusal{502, err.Error()}
	}
	return nil, nil
}

func (s *Site) deleteChannel(r *request) (any, error) {
	c, err := s.db.Channel(r.id())
	if err != nil {
		return nil, err
	}
	if c == nil {
		return nil, errNotFound
	}
	s.audit(r.user.Name, "Notifications removed", c.Name, true)
	return nil, s.db.DeleteChannel(c.ID)
}
