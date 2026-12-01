package ai

import (
 "context"
 "crypto/rand"
 "database/sql"
 "encoding/hex"
 "errors"
 "net/http"
 "unicode/utf8"
)

type ServerNotes struct {
 Notes string `json:"notes"`
 Revision string `json:"revision"`
}

func (s *Store) LoadNotes(ctx context.Context, id string) (ServerNotes, error) {
 var notes ServerNotes
 var encrypted string
 err := s.db.QueryRowContext(ctx, `SELECT encrypted_notes,revision FROM ai_server_notes WHERE server_id=$1`, id).Scan(&encrypted, &notes.Revision)
 if errors.Is(err, sql.ErrNoRows) { return notes, nil }
 if err != nil { return notes, err }
 notes.Notes, err = s.cipher.Decrypt(encrypted)
 return notes, err
}

func (h *Handler) serverNotes(w http.ResponseWriter, r *http.Request) {
 id := r.URL.Query().Get("serverId")
 if id == "" || len(id) > 200 || h.resolveTarget == nil { fail(w,400,"select a server first"); return }
 if _,_,err := h.resolveTarget(r.Context(),id); err != nil { fail(w,404,"server unavailable"); return }
 if r.Method == http.MethodGet {
  notes, err := h.store.LoadNotes(r.Context(), id)
  if err != nil { fail(w,500,"unable to load server notes"); return }
  respond(w,200,notes); return
 }
 if r.Method != http.MethodPut { fail(w,405,"method not allowed"); return }
 var in ServerNotes
 if decode(w,r,&in) != nil || !utf8.ValidString(in.Notes) || len(in.Notes)>8000 || len(in.Revision)>100 { fail(w,400,"server notes must be at most 8 KB"); return }
 h.mu.Lock(); defer h.mu.Unlock()
 old,err := h.store.LoadNotes(r.Context(),id)
 if err != nil { fail(w,500,"unable to load server notes"); return }
 if old.Revision != in.Revision { fail(w,409,"Server notes changed. Reload before saving."); return }
 encrypted,err := h.store.cipher.Encrypt(in.Notes)
 if err != nil { fail(w,500,"unable to save server notes"); return }
 var token [16]byte
 if _,err = rand.Read(token[:]); err != nil { fail(w,500,"unable to save server notes"); return }
 revision := hex.EncodeToString(token[:])
 result,err := h.store.db.ExecContext(r.Context(), `INSERT INTO ai_server_notes(server_id,encrypted_notes,revision) VALUES($1,$2,$3) ON CONFLICT(server_id) DO UPDATE SET encrypted_notes=excluded.encrypted_notes,revision=excluded.revision WHERE ai_server_notes.revision=$4`, id,encrypted,revision,in.Revision)
 if err != nil { fail(w,500,"unable to save server notes"); return }
 count,err := result.RowsAffected()
 if err != nil || count != 1 { fail(w,409,"Server notes changed. Reload before saving."); return }
 respond(w,200,ServerNotes{Notes:in.Notes,Revision:revision})
}
