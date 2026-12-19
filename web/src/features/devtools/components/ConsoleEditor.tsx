import { useEffect, useMemo, useRef, useState } from 'react';
import Editor, { loader, type OnMount } from '@monaco-editor/react';

import type * as Monaco from 'monaco-editor/editor/editor.api';
import { useTranslation } from 'react-i18next';

loader.config({ paths: { vs: '/monaco/vs' } });

type Props = { value: string; onChange: (value: string) => void; onRun: (value: string) => void; indices: string[]; height?: string; onReady?: (actions: { format: () => void }) => void };

const ENDPOINTS = [
  '/_cluster/health', '/_cluster/stats', '/_cluster/settings', '/_cluster/allocation/explain',
  '/_nodes', '/_nodes/stats', '/_nodes/hot_threads', '/_cat/indices', '/_cat/shards', '/_cat/nodes',
  '/_cat/thread_pool', '/_cat/segments', '/_cat/allocation', '/_cat/recovery',
  '/_index_template', '/_component_template', '/_template', '/_ilm/policy', '/_snapshot',
  '/{index}/_search', '/{index}/_count', '/{index}/_mapping', '/{index}/_settings',
  '/{index}/_field_caps?fields=*', '/{index}/_refresh', '/{index}/_validate/query',
];
const BODY: Record<string, string> = {
  query: '{\n  "match_all": {}\n}',
  match_all: '{}',
  match: '{\n  "FIELD": "VALUE"\n}',
  term: '{\n  "FIELD": "VALUE"\n}',
  range: '{\n  "FIELD": {\n    "gte": "VALUE"\n  }\n}',
  bool: '{\n  "must": [],\n  "filter": [],\n  "should": [],\n  "must_not": []\n}',
  aggs: '{\n  "NAME": {\n    "terms": {\n      "field": "FIELD",\n      "size": 10\n    }\n  }\n}',
  sort: '[{ "@timestamp": { "order": "desc" } }]',
  size: '10',
  from: '0',
  track_total_hits: 'true',
  _source: 'true',
};

export function ConsoleEditor({ value, onChange, onRun, indices, height = '420px', onReady }: Props) {
  const { t } = useTranslation('features');
  const tRef = useRef(t);
  tRef.current = t;
  const runRef = useRef(onRun);
  const indicesRef = useRef(indices);
  runRef.current = onRun;
  indicesRef.current = indices;
  const editorRef = useRef<Monaco.editor.IStandaloneCodeEditor | null>(null);
  const handleMount: OnMount = (editor, monaco) => {
    editorRef.current = editor;
    onReady?.({ format: () => { void editor.getAction('editor.action.formatDocument')?.run(); editor.focus(); } });
    monaco.languages.register({ id: 'inspect-console' });
    monaco.languages.setMonarchTokensProvider('inspect-console', {
      tokenizer: {
        root: [
          [/^(\s*)(GET|POST|PUT|PATCH|DELETE|HEAD)(\s+)(\/[^\s]+)/, ['', 'keyword', '', 'type.identifier']],
          [/^\s*#.*$/, 'comment'],
          [/^\s*\/\/.*$/, 'comment'],
          [/\/\*.*?\*\//, 'comment'],
          [/"([^"\\]|\\.)*"(?=\s*:)/, 'string.key'],
          [/"([^"\\]|\\.)*"/, 'string'],
          [/\b(true|false|null)\b/, 'keyword.json'],
          [/-?\d+(\.\d+)?([eE][+-]?\d+)?/, 'number'],
          [/[{}\[\]]/, '@brackets'],
          [/[,:]/, 'delimiter'],
        ],
      },
    });
    const formatter = monaco.languages.registerDocumentFormattingEditProvider('inspect-console', {
      provideDocumentFormattingEdits: (model: Monaco.editor.ITextModel) => {
        const text = model.getValue();
        const newline = text.indexOf('\n');
        if (newline < 0) return [];
        const body = text.slice(newline + 1).trim();
        if (!body) return [];
        try {
          const formatted = JSON.stringify(JSON.parse(body), null, 2);
          return [{ range: model.getFullModelRange(), text: `${text.slice(0, newline)}\n${formatted}` }];
        } catch { return []; }
      },
    });
    const provider = monaco.languages.registerCompletionItemProvider('inspect-console', {
      triggerCharacters: ['/', '_', '?', '&', '"', ':', '{', ',', '.'],
      provideCompletionItems: (model: Monaco.editor.ITextModel, position: Monaco.Position) => {
        const textBefore = model.getValueInRange({ startLineNumber: 1, startColumn: 1, endLineNumber: position.lineNumber, endColumn: position.column });
        const currentLine = model.getLineContent(position.lineNumber);
        const beforeCursor = currentLine.slice(0, position.column - 1);
        const inBody = /^\s*[\[{,}"]/.test(currentLine) || (textBefore.match(/\{/g)?.length ?? 0) > (textBefore.match(/\}/g)?.length ?? 0);
        const word = model.getWordUntilPosition(position);
        const range = { startLineNumber: position.lineNumber, endLineNumber: position.lineNumber, startColumn: word.startColumn, endColumn: word.endColumn };
        const items: Monaco.languages.CompletionItem[] = [];
        const add = (label: string, insertText: string, detail: string, kind: Monaco.languages.CompletionItemKind, snippet = false) => items.push({ label, filterText: label, insertText, detail, kind, range, insertTextRules: snippet ? monaco.languages.CompletionItemInsertTextRule.InsertAsSnippet : undefined });
        if (inBody) {
          const valueContext = /:\s*(?:"[^"]*)?$/.test(beforeCursor);
          const parent = [...textBefore.matchAll(/"(query|aggs|aggregations|bool|terms|range)"\s*:/g)].pop()?.[1];
          if (valueContext) {
            ['asc','desc','true','false','AND','OR','now-1d','now-7d'].forEach(v => add(v, v, tRef.current('Value'), monaco.languages.CompletionItemKind.Value));
          } else {
            const contextual = parent === 'query' ? ['match_all','match','multi_match','term','terms','range','bool','exists','wildcard','prefix','query_string','simple_query_string','nested','ids'] : parent === 'aggs' || parent === 'aggregations' ? ['terms','date_histogram','histogram','avg','sum','min','max','cardinality','percentiles','filter','filters','composite'] : parent === 'bool' ? ['must','filter','should','must_not','minimum_should_match'] : parent === 'terms' ? ['field','size','order','include','exclude','min_doc_count','shard_size'] : parent === 'range' ? ['gte','gt','lte','lt','format','time_zone'] : Object.keys(BODY);
            contextual.forEach(key => { const template = BODY[key]; add(key, template ? `"${key}": ${template}` : `"${key}": `, tRef.current('Elasticsearch request body'), monaco.languages.CompletionItemKind.Property, Boolean(template)); });
          }
        } else {
          ENDPOINTS.forEach(path => add(path, path, tRef.current('Elasticsearch REST API'), monaco.languages.CompletionItemKind.Function));
          indicesRef.current.forEach(name => add(name, name, tRef.current('Index'), monaco.languages.CompletionItemKind.Reference));
          ['GET','POST','PUT','PATCH','DELETE'].forEach(method => add(method, method, tRef.current('HTTP method'), monaco.languages.CompletionItemKind.Keyword));
          ['pretty=true','human=true','filter_path=','format=json','allow_no_indices=true','ignore_unavailable=true','expand_wildcards=all'].forEach(param => add(param, param, tRef.current('URL parameter'), monaco.languages.CompletionItemKind.Property));
        }
        return { suggestions: items };
      },
    });
    editor.addAction({
      id: 'inspect-console-run', label: 'Run current request', keybindings: [monaco.KeyMod.CtrlCmd | monaco.KeyCode.Enter],
      run: () => runRef.current(editor.getValue()),
    });
    editor.addAction({ id: 'inspect-console-format', label: 'Format request body', keybindings: [monaco.KeyMod.CtrlCmd | monaco.KeyCode.KeyI], run: () => editor.getAction('editor.action.formatDocument')?.run() });
    let runDecoration = editor.deltaDecorations([], [{ range: new monaco.Range(1, 1, 1, 1), options: { glyphMarginClassName: 'inspect-console-run-glyph', glyphMarginHoverMessage: { value: 'Run this request' }, stickiness: monaco.editor.TrackedRangeStickiness.NeverGrowsWhenTypingAtEdges } }]);
    const mouseListener = editor.onMouseDown(event => { if (event.target.type === monaco.editor.MouseTargetType.GUTTER_GLYPH_MARGIN && event.target.position?.lineNumber === 1) runRef.current(editor.getValue()); });
    editor.focus();
    return () => { mouseListener.dispose(); editor.deltaDecorations(runDecoration, []); editorRef.current = null; provider.dispose(); formatter.dispose(); };
  };
  const detectDarkTheme = () => typeof document !== 'undefined' && (document.documentElement.classList.contains('dark') || document.body.classList.contains('theme-dark') || Boolean(document.querySelector('.app-shell')?.classList.contains('theme-dark')));
  const [isDark, setIsDark] = useState(detectDarkTheme);
  useEffect(() => { if (typeof document === 'undefined') return; const observer = new MutationObserver(() => setIsDark(detectDarkTheme())); const options = { attributes: true, attributeFilter: ['class'] as string[] }; observer.observe(document.documentElement, options); observer.observe(document.body, options); const shell = document.querySelector('.app-shell'); if (shell) observer.observe(shell, options); return () => observer.disconnect(); }, []);
  const editorTheme = isDark ? 'vs-dark' : 'vs';
  return <div className="inspect-console-editor overflow-hidden rounded-xl border" style={{ height, minHeight: 240 }}>
    <Editor height="100%" language="inspect-console" theme={isDark ? 'vs-dark' : 'vs'} value={value} onMount={(editor, monaco) => { monaco.editor.setTheme(editorTheme); handleMount(editor, monaco); }} onChange={next => onChange(next ?? '')} options={{ automaticLayout: true, minimap: { enabled: false }, fontSize: 13, lineHeight: 22, fontFamily: 'ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace', wordWrap: 'on', autoIndent: 'full', formatOnPaste: true, formatOnType: true, scrollBeyondLastLine: false, tabSize: 2, insertSpaces: true, suggestOnTriggerCharacters: true, quickSuggestions: { other: true, comments: false, strings: true }, parameterHints: { enabled: true }, folding: true, renderLineHighlight: 'line', lineNumbers: 'on', glyphMargin: true, padding: { top: 12, bottom: 12 }, scrollbar: { verticalScrollbarSize: 10, horizontalScrollbarSize: 10 } }} />
  </div>;
}
