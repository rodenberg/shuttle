package secrets

// migratingStore keeps secrets in a primary store and moves each secret an
// older version left in the legacy store over on first read, removing the
// old copy.
type migratingStore struct {
	primary Store
	legacy  Store
}

func (store migratingStore) Get(name string) (string, bool, error) {
	value, found, err := store.primary.Get(name)
	if err != nil || found {
		return value, found, err
	}
	value, found, err = store.legacy.Get(name)
	if err != nil || !found {
		return "", false, err
	}
	if err := store.primary.Set(name, value); err != nil {
		// The old copy stays until the move succeeds.
		return value, true, nil
	}
	_ = store.legacy.Delete(name)
	return value, true, nil
}

func (store migratingStore) Set(name string, value string) error {
	if err := store.primary.Set(name, value); err != nil {
		return err
	}
	return store.legacy.Delete(name)
}

func (store migratingStore) Delete(name string) error {
	if err := store.primary.Delete(name); err != nil {
		return err
	}
	return store.legacy.Delete(name)
}
