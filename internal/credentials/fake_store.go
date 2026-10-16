package credentials

// MemStore is an in-memory Store for tests.
type MemStore struct {
	data        map[string]string
	unavailable bool
}

// NewMemStore returns an empty MemStore.
func NewMemStore() *MemStore {
	return &MemStore{data: map[string]string{}}
}

// SetUnavailable makes every subsequent call fail with ErrUnavailable,
// simulating a credential store the OS cannot reach.
func (m *MemStore) SetUnavailable(unavailable bool) {
	m.unavailable = unavailable
}

func (m *MemStore) key(service, account string) string { return service + "/" + account }

func (m *MemStore) Get(service, account string) (string, error) {
	if m.unavailable {
		return "", ErrUnavailable
	}
	value, ok := m.data[m.key(service, account)]
	if !ok {
		return "", ErrNotFound
	}
	return value, nil
}

func (m *MemStore) Set(service, account, secret string) error {
	if m.unavailable {
		return ErrUnavailable
	}
	m.data[m.key(service, account)] = secret
	return nil
}

func (m *MemStore) Delete(service, account string) error {
	if m.unavailable {
		return ErrUnavailable
	}
	if _, ok := m.data[m.key(service, account)]; !ok {
		return ErrNotFound
	}
	delete(m.data, m.key(service, account))
	return nil
}
