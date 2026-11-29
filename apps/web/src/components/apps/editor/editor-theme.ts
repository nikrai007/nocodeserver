import { HighlightStyle, LanguageDescription, syntaxHighlighting } from "@codemirror/language";
import { languages } from "@codemirror/language-data";
import { tags } from "@lezer/highlight";
import { EditorView, type Extension } from "@uiw/react-codemirror";
import { getHighlightLanguage } from "@/src/lib/files/file-type";

const palette = {
  "--ncs-editor-syntax-keyword": "var(--finder-accent)",
  "--ncs-editor-syntax-string": "color-mix(in oklab, var(--finder-accent) 45%, var(--app-fg))",
  "--ncs-editor-syntax-number": "color-mix(in oklab, var(--app-fg) 75%, var(--app-muted))",
  "--ncs-editor-syntax-type": "color-mix(in oklab, var(--finder-accent) 70%, var(--app-fg))",
  "--ncs-editor-syntax-function": "var(--app-title)",
  "--ncs-editor-syntax-property": "var(--app-muted)",
  "--ncs-editor-syntax-comment": "color-mix(in oklab, var(--app-muted) 70%, transparent)",
} as const;

export const ncsEditorTheme = EditorView.theme(
  {
    "&": {
      ...palette,
      height: "100%",
      color: "var(--app-fg)",
      backgroundColor: "transparent",
    },
    "&.cm-focused": { outline: "none" },
    ".cm-scroller": {
      fontFamily: "var(--font-geist-mono), ui-monospace, SFMono-Regular, Menlo, monospace",
      fontSize: "12.5px",
      lineHeight: "1.65",
    },
    ".cm-content": { padding: "12px 0", caretColor: "var(--finder-accent)" },
    ".cm-line": { padding: "0 12px" },
    ".cm-gutters": {
      backgroundColor: "transparent",
      color: "var(--app-muted)",
      border: "none",
      opacity: "0.65",
    },
    ".cm-activeLine": { backgroundColor: "var(--app-hover)" },
    ".cm-activeLineGutter": { backgroundColor: "transparent", color: "var(--app-fg)" },
    ".cm-selectionBackground, &.cm-focused .cm-selectionBackground, ::selection": {
      backgroundColor: "var(--app-selected)",
    },
    ".cm-cursor, .cm-dropCursor": { borderLeftColor: "var(--finder-accent)" },
    ".cm-foldPlaceholder": {
      backgroundColor: "var(--app-card)",
      border: "1px solid var(--app-border)",
      color: "var(--app-muted)",
    },
    ".cm-tooltip": {
      backgroundColor: "var(--menu-bg)",
      border: "1px solid var(--menu-border)",
      color: "var(--menu-fg)",
    },
    ".cm-panels": { backgroundColor: "var(--app-bg-2)", color: "var(--app-fg)" },
    ".cm-searchMatch": { backgroundColor: "var(--app-selected)" },
  },
  { dark: true },
);

export const ncsHighlightStyle = HighlightStyle.define([
  { tag: tags.comment, color: "var(--ncs-editor-syntax-comment)", fontStyle: "italic" },
  {
    tag: [
      tags.keyword,
      tags.controlKeyword,
      tags.definitionKeyword,
      tags.operatorKeyword,
      tags.modifier,
    ],
    color: "var(--ncs-editor-syntax-keyword)",
  },
  {
    tag: [tags.string, tags.character, tags.regexp, tags.attributeValue],
    color: "var(--ncs-editor-syntax-string)",
  },
  {
    tag: [tags.number, tags.integer, tags.float, tags.bool, tags.null, tags.atom, tags.unit],
    color: "var(--ncs-editor-syntax-number)",
  },
  {
    tag: [tags.function(tags.variableName), tags.function(tags.propertyName), tags.macroName],
    color: "var(--ncs-editor-syntax-function)",
  },
  {
    tag: [tags.typeName, tags.className, tags.namespace, tags.tagName],
    color: "var(--ncs-editor-syntax-type)",
  },
  {
    tag: [tags.propertyName, tags.attributeName, tags.labelName],
    color: "var(--ncs-editor-syntax-property)",
  },
  { tag: [tags.heading, tags.strong], color: "var(--app-title)", fontWeight: "600" },
  { tag: [tags.link, tags.url], color: "var(--finder-accent)", textDecoration: "underline" },
  {
    tag: [tags.punctuation, tags.bracket, tags.separator, tags.operator],
    color: "var(--ncs-editor-syntax-property)",
  },
  { tag: tags.emphasis, fontStyle: "italic" },
]);

export const ncsHighlighting: Extension = syntaxHighlighting(ncsHighlightStyle);

export function languageDescription(fileName: string) {
  const base = fileName.split("/").pop() || fileName;
  const byFilename = LanguageDescription.matchFilename(languages, base);
  if (byFilename) return byFilename;
  const key = getHighlightLanguage(base);
  if (!key) return null;
  return LanguageDescription.matchLanguageName(languages, key, false);
}
