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
 query:=`SELECT encrypted_notes,revision FROM ai_server_notes WHERE server_id=$1`
 args:=[]any{id}
 if s.ownerID!="" { query=`SELECT COALESCE(n.encrypted_notes,''),COALESCE(n.revision,'') FROM servers s LEFT JOIN ai_server_notes n ON n.server_id=s.id WHERE s.id=$1 AND s.owner_id=$2`;args=append(args,s.ownerID) }
 err := s.db.QueryRowContext(ctx, query,args...).Scan(&encrypted, &notes.Revision)
 if errors.Is(err, sql.ErrNoRows) && s.ownerID=="" { return notes, nil }
 if err != nil { return notes, err }
 if encrypted=="" && notes.Revision=="" { return notes,nil }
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
 result,err := h.store.db.ExecContext(r.Context(), `INSERT INTO ai_server_notes(server_id,encrypted_notes,revision) SELECT $1,$2,$3 FROM servers WHERE id=$1 AND ($5='' OR owner_id=$5) ON CONFLICT(server_id) DO UPDATE SET encrypted_notes=excluded.encrypted_notes,revision=excluded.revision WHERE ai_server_notes.revision=$4`, id,encrypted,revision,in.Revision,h.store.ownerID)
 if err != nil { fail(w,500,"unable to save server notes"); return }
 count,err := result.RowsAffected()
 if err != nil || count != 1 { fail(w,409,"Server notes changed. Reload before saving."); return }
 respond(w,200,ServerNotes{Notes:in.Notes,Revision:revision})
}
