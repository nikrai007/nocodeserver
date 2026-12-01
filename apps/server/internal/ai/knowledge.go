package ai

import (
 "embed"
 "errors"
 "io"
 "io/fs"
 "os"
 "strings"
 "unicode/utf8"
)

//go:embed "NCS AI context/*.md"
var knowledgeFiles embed.FS

func productKnowledge() (string, error) {
 var source fs.FS
 if dir := strings.TrimSpace(os.Getenv("NOCODE_AI_CONTEXT_DIR")); dir != "" {
  source = os.DirFS(dir)
 } else {
  var err error
  source, err = fs.Sub(knowledgeFiles, "NCS AI context")
  if err != nil { return "", err }
 }
 return readKnowledge(source)
}

func readKnowledge(source fs.FS) (string, error) {
 entries, err := fs.ReadDir(source, ".")
 if err != nil { return "", err }
 var content strings.Builder
 count := 0
 for _, entry := range entries {
  if !strings.HasSuffix(strings.ToLower(entry.Name()), ".md") { continue }
  info, err := entry.Info()
  if err != nil || !info.Mode().IsRegular() || entry.Type()&fs.ModeSymlink != 0 { return "", errors.New("invalid context file") }
  count++
  if count > 20 { return "", errors.New("too many context files") }
  file, err := source.Open(entry.Name())
  if err != nil { return "", err }
  data, readErr := io.ReadAll(io.LimitReader(file, 32769))
  file.Close()
  if readErr != nil { return "", readErr }
  if !utf8.Valid(data) || content.Len()+len(data)+len(entry.Name())+5 > 32768 { return "", errors.New("context exceeds limit or is not UTF-8") }
  content.WriteString("\n# " + entry.Name() + "\n")
  content.Write(data)
 }
 if count == 0 { return "", errors.New("no Markdown context files") }
 return content.String(), nil
}
