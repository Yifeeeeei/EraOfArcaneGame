package game

// behaviorTable is the fully loaded behavior set of a frozen registry. Its
// open addressing replaces a string-keyed map on the hottest lookup.
type behaviorTable [8192]struct {
	number   uint32
	used     bool
	behavior CardBehavior
}

func behaviorNumber(s string) uint32 {
	n := uint32(0)
	for i := range len(s) {
		n = n*10 + uint32(s[i]-'0')
	}
	return n
}

func (t *behaviorTable) lookup(number string) CardBehavior {
	n := behaviorNumber(number)
	for i := n % uint32(len(t)); t[i].used; i = (i + 1) % uint32(len(t)) {
		if t[i].number == n {
			return t[i].behavior
		}
	}
	return nil
}

// Freeze loads every registered behavior. Lookups then skip the lock, which
// parallel look-ahead games would otherwise contend for. Registering another
// behavior thaws the registry again.
func (r *EffectRegistry) Freeze() {
	if r.frozen.Load() != nil {
		return
	}
	r.mu.RLock()
	numbers := make([]string, 0, len(r.behaviorFactories))
	for number := range r.behaviorFactories {
		numbers = append(numbers, number)
	}
	r.mu.RUnlock()
	t := &behaviorTable{}
	for _, number := range numbers {
		behavior, n := r.ensureBehaviorLoaded(number), behaviorNumber(number)
		i := n % uint32(len(t))
		for t[i].used {
			i = (i + 1) % uint32(len(t))
		}
		t[i].number, t[i].used, t[i].behavior = n, true, behavior
	}
	r.frozen.Store(t)
}
