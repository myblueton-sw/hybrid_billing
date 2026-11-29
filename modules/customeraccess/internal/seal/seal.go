package seal

type identity struct {
	owner any
}

type Key struct {
	id *identity
}

func NewKey() Key { return Key{id: &identity{}} }

func (k Key) Valid() bool { return k.id != nil }

func (k Key) Bind(owner any) bool {
	if k.id == nil || owner == nil || k.id.owner != nil {
		return false
	}
	k.id.owner = owner
	return true
}

func (k Key) Owns(candidate any) bool {
	return k.id != nil && k.id.owner != nil && k.id.owner == candidate
}

type Seal struct {
	key Key
}

func New(key Key) Seal { return Seal{key: key} }

func (s Seal) Valid() bool { return s.key.Valid() }

func (s Seal) Key() Key { return s.key }
