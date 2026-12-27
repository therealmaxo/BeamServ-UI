package web

import (
	"math"
	"slices"

	"github.com/therealmaxo/BeamServ-UI/internal/auth"
	"github.com/therealmaxo/BeamServ-UI/internal/store"
)

// mayManage tells whether somebody can look after accounts with these rights: nobody may give or take
// what they do not have themselves.
func mayManage(u *auth.User, isOwner bool, rights map[string][]string) bool {
	if u.Owner {
		return true
	}
	if isOwner {
		return false
	}
	for server, list := range rights {
		if !u.Can(server, auth.Accounts) || slices.ContainsFunc(list, func(right string) bool { return !u.Can(server, right) }) {
			return false
		}
	}
	return true
}

func (s *Site) listAccounts(r *request) (any, error) {
	all, err := s.db.Accounts()
	if err != nil {
		return nil, err
	}
	visible := slices.DeleteFunc(all, func(a store.Account) bool { return !mayManage(r.user, a.Owner, a.Rights) })
	return map[string]any{"rights": auth.AllRights, "accounts": visible}, nil
}

func (s *Site) saveAccount(r *request) (any, error) {
	var input struct {
		ID       int64
		Name     string
		Password string
		Owner    bool
		Active   bool
		Rights   map[string][]string
	}
	if err := r.read(&input); err != nil {
		return nil, err
	}
	rights, err := s.cleanRights(input.Rights)
	if err != nil {
		return nil, err
	}
	a := store.Account{CreatedBy: r.user.Name}
	action := "Account created"
	if input.ID != 0 {
		if a, err = s.manageable(r.user, input.ID); err != nil {
			return nil, err
		}
		action = "Account changed"
	} else if a.Name, err = s.freeName(input.Name); err != nil {
		return nil, err
	}
	if !mayManage(r.user, input.Owner, rights) {
		return nil, refusal{403, "You can only grant rights you have yourself"}
	}
	a.Owner, a.Active, a.Rights = input.Owner, input.Active, rights
	if input.Password != "" || a.ID == 0 {
		if err := checkPassword(input.Password); err != nil {
			return nil, err
		}
		a.Password = auth.Hash(input.Password)
	}
	if err := s.db.SaveAccount(a); err != nil {
		return nil, err
	}
	s.auth.Forget(auth.Web, a.ID)
	s.audit(r.user.Name, action, a.Name, true)
	return nil, nil
}

func (s *Site) cleanRights(input map[string][]string) (map[string][]string, error) {
	rights := map[string][]string{}
	for server, list := range input {
		if s.servers.Get(server) == nil {
			continue // was removed in the meantime
		}
		for _, right := range list {
			if !slices.Contains(auth.AllRights, right) {
				return nil, invalid("Unknown right")
			}
		}
		rights[server] = slices.Compact(slices.Sorted(slices.Values(list)))
	}
	return rights, nil
}

func (s *Site) freeName(name string) (string, error) {
	name, err := cleanName(name)
	if err != nil {
		return "", err
	}
	if len(name) < 3 {
		return "", invalid("The name needs at least 3 characters")
	}
	inPanel, err := s.auth.PanelHas(name)
	if err != nil {
		return "", refusal{503, "The Pterodactyl panel is not reachable"}
	}
	existing, err := s.db.AccountByName(name)
	if err != nil {
		return "", err
	}
	if inPanel || existing != nil {
		return "", invalid("This name is taken")
	}
	return name, nil
}

// manageable returns an account if the user may change it.
func (s *Site) manageable(u *auth.User, id int64) (store.Account, error) {
	a, err := s.db.Account(id)
	switch {
	case err != nil:
		return store.Account{}, err
	case a == nil:
		return store.Account{}, refusal{404, "Account not found"}
	case u.Kind == auth.Web && u.ID == a.ID:
		return store.Account{}, refusal{403, "Only somebody else can change your own account"}
	case !mayManage(u, a.Owner, a.Rights):
		return store.Account{}, errForbidden
	}
	return *a, nil
}

func (s *Site) deleteAccount(r *request) (any, error) {
	a, err := s.manageable(r.user, r.id())
	if err != nil {
		return nil, err
	}
	if err := s.db.DeleteAccount(a.ID); err != nil {
		return nil, err
	}
	s.auth.Forget(auth.Web, a.ID)
	s.audit(r.user.Name, "Account deleted", a.Name, true)
	return nil, nil
}

func (s *Site) listAudit(r *request) (any, error) {
	before := r.number("before", math.MaxInt64)
	const page = 80
	if r.user.Owner {
		return s.db.Audits(before, page)
	}
	var visible []string
	for id := range r.user.Rights {
		if r.user.Can(id, auth.Accounts) {
			visible = append(visible, id)
		}
	}
	return s.db.AuditsOf(visible, before, page)
}
