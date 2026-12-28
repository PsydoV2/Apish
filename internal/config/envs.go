package config

import "slices"

const envsFile = "envs.json"

// EnvVar is a single variable of an environment.
type EnvVar struct {
	Key   string `json:"key"`
	Value string `json:"value"`
}

// Environment is a named set of variables.
type Environment struct {
	Name string   `json:"name"`
	Vars []EnvVar `json:"vars"`
}

// Environments holds all environments and which one is active.
type Environments struct {
	Active int           `json:"active"` // -1 = none selected
	Envs   []Environment `json:"envs"`
}

// ActiveName returns the name of the active environment, or "".
func (e Environments) ActiveName() string {
	if e.Active < 0 || e.Active >= len(e.Envs) {
		return ""
	}
	return e.Envs[e.Active].Name
}

// VarMap returns the variables of the active environment.
func (e Environments) VarMap() map[string]string {
	if e.Active < 0 || e.Active >= len(e.Envs) {
		return nil
	}
	vars := e.Envs[e.Active].Vars
	m := make(map[string]string, len(vars))
	for _, v := range vars {
		if v.Key != "" {
			m[v.Key] = v.Value
		}
	}
	return m
}

// Delete returns the environments without entry i. The active environment stays
// the same; deleting the active one leaves none selected.
func (e Environments) Delete(i int) Environments {
	if i < 0 || i >= len(e.Envs) {
		return e
	}
	e.Envs = slices.Delete(slices.Clone(e.Envs), i, i+1)
	switch {
	case i == e.Active:
		e.Active = -1
	case i < e.Active:
		e.Active--
	}
	return e
}

// Set returns the environments with entry i replaced, or appended if i is the
// current length.
func (e Environments) Set(i int, env Environment) Environments {
	e.Envs = slices.Clone(e.Envs)
	if i == len(e.Envs) {
		e.Envs = append(e.Envs, env)
	} else {
		e.Envs[i] = env
	}
	return e
}

// LoadEnvs reads the environments. There are none on first start.
func LoadEnvs() (Environments, error) {
	e := Environments{Active: -1}
	if err := load(envsFile, &e); err != nil {
		return Environments{Active: -1}, err
	}
	if e.Active >= len(e.Envs) || e.Active < 0 {
		e.Active = -1
	}
	return e, nil
}

// EnvsWriter snapshots e and returns a function that saves it.
func EnvsWriter(e Environments) func() error { return writer(envsFile, e) }

// WithVar returns the environments with a variable of the active one set.
func (e Environments) WithVar(key, value string) Environments {
	if e.Active < 0 || e.Active >= len(e.Envs) {
		return e
	}
	env := e.Envs[e.Active]
	env.Vars = slices.Clone(env.Vars)
	if i := slices.IndexFunc(env.Vars, func(v EnvVar) bool { return v.Key == key }); i >= 0 {
		env.Vars[i].Value = value
	} else {
		env.Vars = append(env.Vars, EnvVar{Key: key, Value: value})
	}
	return e.Set(e.Active, env)
}
