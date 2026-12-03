package auth

import (
	"bytes"
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"regexp"
)

var ErrPreferencesConflict = errors.New("preferences changed")
var errPreferencesInvalid = errors.New("invalid preferences")

// This phase accepts appearance and core-app visibility preferences. Adding fields
// requires explicit defaults/read compatibility; arbitrary data is not persisted.
const defaultPreferences = `{"theme":"dark","appearance":"ncsos","shell":{"accent":"#d0bcff","blur":14,"opacity":94,"radius":18,"right":false,"compact":false,"reduced":false,"clock12":false,"surfaceMode":"solid","glassTone":"auto","materialDockCollapsed":false,"glassIntensity":72,"glassSaturation":160,"glassTint":14,"glassEdge":62},"dock":{"hideMode":"always","order":["servers","dashboard","files","terminal","editor","applications","domains","databases","settings"]},"wallpaper":{"dark":"wallpaper-1","light":"wallpaper-1"}}`

type PreferenceDocument struct {
	Revision    string         `json:"revision"`
	Preferences map[string]any `json:"preferences"`
}

func defaultPreferenceDocument() PreferenceDocument {
	var preferences map[string]any
	_ = json.Unmarshal([]byte(defaultPreferences), &preferences)
	preferences["hiddenApps"] = []any{}
	return PreferenceDocument{Preferences: preferences}
}

// parsePreferenceJSON rejects duplicate object fields, trailing values, and
// excessive nesting before shape validation. Input is independently size-bounded.
func parsePreferenceJSON(raw []byte) (any, error) {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	var read func(int) (any, error)
	read = func(depth int) (any, error) {
		if depth > 8 {
			return nil, errPreferencesInvalid
		}
		token, err := decoder.Token()
		if err != nil {
			return nil, errPreferencesInvalid
		}
		delim, ok := token.(json.Delim)
		if !ok {
			return token, nil
		}
		switch delim {
		case '{':
			value := map[string]any{}
			for decoder.More() {
				keyToken, err := decoder.Token()
				if err != nil {
					return nil, errPreferencesInvalid
				}
				key, ok := keyToken.(string)
				if !ok {
					return nil, errPreferencesInvalid
				}
				if _, exists := value[key]; exists {
					return nil, errPreferencesInvalid
				}
				child, err := read(depth + 1)
				if err != nil {
					return nil, err
				}
				value[key] = child
			}
			end, err := decoder.Token()
			if err != nil || end != json.Delim('}') {
				return nil, errPreferencesInvalid
			}
			return value, nil
		case '[':
			value := []any{}
			for decoder.More() {
				child, err := read(depth + 1)
				if err != nil {
					return nil, err
				}
				value = append(value, child)
			}
			end, err := decoder.Token()
			if err != nil || end != json.Delim(']') {
				return nil, errPreferencesInvalid
			}
			return value, nil
		default:
			return nil, errPreferencesInvalid
		}
	}
	value, err := read(0)
	if err != nil {
		return nil, err
	}
	if _, err = decoder.Token(); err != io.EOF {
		return nil, errPreferencesInvalid
	}
	return value, nil
}

func preferenceShape(value, expected any) bool {
	switch template := expected.(type) {
	case map[string]any:
		object, ok := value.(map[string]any)
		if !ok || len(object) != len(template) {
			return false
		}
		for key, field := range template {
			if !preferenceShape(object[key], field) {
				return false
			}
		}
		return true
	case []any:
		items, ok := value.([]any)
		if !ok || len(items) != len(template) {
			return false
		}
		for _, item := range items {
			if _, ok := item.(string); !ok {
				return false
			}
		}
		return true
	case string:
		_, ok := value.(string)
		return ok
	case bool:
		_, ok := value.(bool)
		return ok
	case float64:
		_, ok := value.(float64)
		return ok
	default:
		return false
	}
}

var preferenceAccent = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)
var preferenceRevision = regexp.MustCompile(`^[0-9a-f]{32}$`)
var preferenceWallpaper = regexp.MustCompile(`^wallpaper-[1-7]$`)

func validPreferences(value map[string]any) bool {
	defaults := defaultPreferenceDocument().Preferences
	hidden, ok := value["hiddenApps"].([]any)
	if !ok || len(hidden) > 11 {
		return false
	}
	allowedHidden := map[string]bool{"browser": true, "studio": true}
	for _, id := range defaults["dock"].(map[string]any)["order"].([]any) {
		allowedHidden[id.(string)] = true
	}
	for _, item := range hidden {
		id, ok := item.(string)
		if !ok || !allowedHidden[id] {
			return false
		}
		delete(allowedHidden, id)
	}
	defaults["hiddenApps"] = hidden
	if !preferenceShape(value, defaults) {
		return false
	}
	if value["theme"] != "dark" && value["theme"] != "light" {
		return false
	}
	if value["appearance"] != "ncsos" && value["appearance"] != "aura" && value["appearance"] != "material-web" {
		return false
	}
	shell := value["shell"].(map[string]any)
	if !preferenceAccent.MatchString(shell["accent"].(string)) {
		return false
	}
	if shell["surfaceMode"] != "solid" && shell["surfaceMode"] != "glass" {
		return false
	}
	if shell["glassTone"] != "auto" && shell["glassTone"] != "light" && shell["glassTone"] != "black" {
		return false
	}
	for key, bounds := range map[string][2]float64{"blur": {0, 30}, "opacity": {60, 100}, "radius": {6, 32}, "glassIntensity": {0, 100}, "glassSaturation": {100, 260}, "glassTint": {0, 60}, "glassEdge": {0, 100}} {
		n := shell[key].(float64)
		if n < bounds[0] || n > bounds[1] {
			return false
		}
	}
	dock := value["dock"].(map[string]any)
	if dock["hideMode"] != "always" && dock["hideMode"] != "auto" {
		return false
	}
	allowed := map[string]bool{}
	for _, id := range defaults["dock"].(map[string]any)["order"].([]any) {
		allowed[id.(string)] = true
	}
	for _, id := range dock["order"].([]any) {
		if !allowed[id.(string)] {
			return false
		}
		delete(allowed, id.(string))
	}
	wallpaper := value["wallpaper"].(map[string]any)
	return preferenceWallpaper.MatchString(wallpaper["dark"].(string)) && preferenceWallpaper.MatchString(wallpaper["light"].(string))
}

func (s *Store) getPreferences(ctx context.Context, owner string) (PreferenceDocument, error) {
	var document, revision sql.NullString
	err := s.db.QueryRowContext(ctx, `SELECT p.document,p.revision FROM users u LEFT JOIN user_preferences p ON p.owner_id=u.id WHERE u.id=$1 AND u.kind='hosted' AND u.disabled_at IS NULL`, owner).Scan(&document, &revision)
	if errors.Is(err, sql.ErrNoRows) {
		return PreferenceDocument{}, ErrInvalidIdentity
	}
	if err != nil {
		return PreferenceDocument{}, err
	}
	if !document.Valid {
		return defaultPreferenceDocument(), nil
	}
	value, err := parsePreferenceJSON([]byte(document.String))
	if err != nil {
		return PreferenceDocument{}, err
	}
	prefs, ok := value.(map[string]any)
	// Older v15 documents gain only this default in memory; keep their CAS revision.
	if ok {
		if _, exists := prefs["hiddenApps"]; !exists {
			prefs["hiddenApps"] = []any{}
		}
	}
	if !ok || !validPreferences(prefs) || !preferenceRevision.MatchString(revision.String) {
		return PreferenceDocument{}, errPreferencesInvalid
	}
	return PreferenceDocument{Revision: revision.String, Preferences: prefs}, nil
}

func (s *Store) putPreferences(ctx context.Context, owner string, document PreferenceDocument) (PreferenceDocument, error) {
	if !validPreferences(document.Preferences) || (document.Revision != "" && !preferenceRevision.MatchString(document.Revision)) {
		return PreferenceDocument{}, errPreferencesInvalid
	}
	raw, err := json.Marshal(document.Preferences)
	if err != nil {
		return PreferenceDocument{}, err
	}
	var random [16]byte
	if _, err := rand.Read(random[:]); err != nil {
		return PreferenceDocument{}, err
	}
	revision := hex.EncodeToString(random[:])
	var result sql.Result
	if document.Revision == "" {
		result, err = s.db.ExecContext(ctx, `INSERT INTO user_preferences(owner_id,document,revision) SELECT id,$2,$3 FROM users WHERE id=$1 AND kind='hosted' AND disabled_at IS NULL ON CONFLICT(owner_id) DO NOTHING`, owner, string(raw), revision)
	} else {
		result, err = s.db.ExecContext(ctx, `UPDATE user_preferences SET document=$2,revision=$3 WHERE owner_id=$1 AND revision=$4 AND EXISTS(SELECT 1 FROM users WHERE id=$1 AND kind='hosted' AND disabled_at IS NULL)`, owner, string(raw), revision, document.Revision)
	}
	if err != nil {
		return PreferenceDocument{}, err
	}
	changed, err := result.RowsAffected()
	if err != nil {
		return PreferenceDocument{}, err
	}
	if changed != 1 {
		return PreferenceDocument{}, ErrPreferencesConflict
	}
	document.Revision = revision
	return document, nil
}
