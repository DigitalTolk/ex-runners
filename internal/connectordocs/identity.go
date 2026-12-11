package connectordocs

import (
	"encoding/json"
	"path/filepath"
	"sort"
	"strings"
)

// identityMax caps the fields IdentitySummary names.
const identityMax = 8

// identityKey reports how useful a key is for saying who the invoker is (0:
// not an identity field). Only these keys are ever named: an identity file
// can hold a whole profile (pay, bank details), and none of that belongs in
// a prompt.
func identityKey(k string) int {
	switch strings.ToLower(k) {
	case "id", "uuid", "user_id", "employee_id", "member_id", "account_id":
		return 4
	case "email", "username", "login", "handle":
		return 3
	case "name", "full_name", "display_name", "first_name", "last_name":
		return 2
	}
	return 0
}

// IdentitySummary is who the invoker is on a connector's service, from its
// _identity.json: the id, email and name fields at the top or one level down
// ("employee.id=…"), so the agent has the ids its filters need without
// reading the file. "" when there is no file or nothing identifying in it.
func IdentitySummary(dir string) string {
	raw, ok := ReadOptional(filepath.Join(dir, "_identity.json"))
	if !ok {
		return ""
	}
	// Numbers stay as written: a float64 would print a long id as 1.234567e+06.
	dec := json.NewDecoder(strings.NewReader(raw))
	dec.UseNumber()
	var doc map[string]any
	if dec.Decode(&doc) != nil {
		return ""
	}
	type field struct {
		path, value string
		rank, depth int
	}
	var found []field
	add := func(path, key string, v any, depth int) {
		rank := identityKey(key)
		if rank == 0 {
			return
		}
		switch t := v.(type) {
		case string:
			if t = strings.TrimSpace(t); t != "" && len(t) <= 120 && !strings.ContainsAny(t, "\n\r") {
				found = append(found, field{path, t, rank, depth})
			}
		case json.Number:
			found = append(found, field{path, t.String(), rank, depth})
		}
	}
	for k, v := range doc {
		if sub, isObj := v.(map[string]any); isObj {
			for sk, sv := range sub {
				add(k+"."+sk, sk, sv, 1)
			}
			continue
		}
		add(k, k, v, 0)
	}
	sort.Slice(found, func(i, j int) bool {
		if found[i].rank != found[j].rank {
			return found[i].rank > found[j].rank
		}
		if found[i].depth != found[j].depth {
			return found[i].depth < found[j].depth
		}
		return found[i].path < found[j].path
	})
	if len(found) > identityMax {
		found = found[:identityMax]
	}
	parts := make([]string, len(found))
	for i, f := range found {
		parts[i] = f.path + "=" + f.value
	}
	return strings.Join(parts, ", ")
}
