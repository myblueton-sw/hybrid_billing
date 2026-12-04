import assert from "node:assert/strict";
import { readdirSync, readFileSync } from "node:fs";
import { join } from "node:path";
import test from "node:test";
import ts from "typescript";

const root = new URL("../", import.meta.url).pathname;

function sources(dir: string): string[] {
  return readdirSync(dir, { withFileTypes: true }).flatMap((entry) => {
    const path = join(dir, entry.name);
    if (entry.isDirectory()) return sources(path);
    return /\.tsx?$/.test(entry.name) && !/\.test\.tsx?$/.test(entry.name) && !entry.name.endsWith(".d.ts") ? [path] : [];
  });
}

const isFunction = (node: ts.Node): node is ts.FunctionLikeDeclaration =>
  ts.isFunctionDeclaration(node) || ts.isFunctionExpression(node) || ts.isArrowFunction(node) || ts.isMethodDeclaration(node);

function isHookCall(node: ts.Node): boolean {
  if (!ts.isCallExpression(node)) return false;
  const callee = node.expression;
  const name = ts.isIdentifier(callee) ? callee.text : ts.isPropertyAccessExpression(callee) && ts.isIdentifier(callee.expression) && callee.expression.text === "React" ? callee.name.text : "";
  return /^use[A-Z]/.test(name);
}

function find(node: ts.Node, match: (n: ts.Node) => boolean): ts.Node | null {
  let hit: ts.Node | null = null;
  const walk = (n: ts.Node) => {
    if (hit) return;
    if (match(n)) {
      hit = n;
      return;
    }
    if (!isFunction(n) && !ts.isClassLike(n)) n.forEachChild(walk);
  };
  walk(node);
  return hit;
}

const wrappers = new Set(["memo", "forwardRef"]);

function componentName(fn: ts.FunctionLikeDeclaration): string {
  if (fn.name && ts.isIdentifier(fn.name)) return fn.name.text;
  const parent = fn.parent;
  if (ts.isVariableDeclaration(parent) && ts.isIdentifier(parent.name)) return parent.name.text;
  if (ts.isExportAssignment(parent)) return "Default";
  if (ts.isFunctionDeclaration(fn) && fn.modifiers?.some((m) => m.kind === ts.SyntaxKind.DefaultKeyword)) return "Default";
  if (ts.isCallExpression(parent)) {
    const callee = parent.expression;
    const name = ts.isIdentifier(callee) ? callee.text : ts.isPropertyAccessExpression(callee) ? callee.name.text : "";
    if (wrappers.has(name)) return ts.isVariableDeclaration(parent.parent) && ts.isIdentifier(parent.parent.name) ? parent.parent.name.text : "Wrapped";
  }
  return "";
}

const iteration = (n: ts.Node) => ts.isForStatement(n) || ts.isForInStatement(n) || ts.isForOfStatement(n) || ts.isWhileStatement(n) || ts.isDoStatement(n);
const shortCircuit = new Set([ts.SyntaxKind.AmpersandAmpersandToken, ts.SyntaxKind.BarBarToken, ts.SyntaxKind.QuestionQuestionToken]);

function conditionalHooks(body: ts.Block): ts.Node[] {
  const hits: ts.Node[] = [];
  const walk = (n: ts.Node, conditional: boolean) => {
    if (isFunction(n) || ts.isClassLike(n)) return;
    if (conditional && isHookCall(n)) hits.push(n);
    if (ts.isIfStatement(n)) {
      walk(n.expression, conditional);
      walk(n.thenStatement, true);
      if (n.elseStatement) walk(n.elseStatement, true);
      return;
    }
    if (iteration(n) || ts.isCaseClause(n) || ts.isDefaultClause(n)) {
      n.forEachChild((c) => walk(c, true));
      return;
    }
    if (ts.isConditionalExpression(n)) {
      walk(n.condition, conditional);
      walk(n.whenTrue, true);
      walk(n.whenFalse, true);
      return;
    }
    if (ts.isBinaryExpression(n) && shortCircuit.has(n.operatorToken.kind)) {
      walk(n.left, conditional);
      walk(n.right, true);
      return;
    }
    n.forEachChild((c) => walk(c, conditional));
  };
  body.statements.forEach((statement) => walk(statement, false));
  return hits;
}

function lateHooks(file: string, text = readFileSync(file, "utf8")): string[] {
  const source = ts.createSourceFile(file, text, ts.ScriptTarget.Latest, true, file.endsWith("x") ? ts.ScriptKind.TSX : ts.ScriptKind.TS);
  const found: string[] = [];
  const at = (n: ts.Node) => source.getLineAndCharacterOfPosition(n.getStart()).line + 1;
  const visit = (node: ts.Node) => {
    const name = isFunction(node) ? componentName(node) : "";
    if (isFunction(node) && node.body && ts.isBlock(node.body) && /^(use[A-Z]|[A-Z])/.test(name)) {
      let returned: ts.Node | null = null;
      for (const statement of node.body.statements) {
        const hook = returned && find(statement, isHookCall);
        if (hook && returned) {
          found.push(`${file.replace(root, "")}:${at(hook)} ${name} calls a hook after the return at line ${at(returned)}`);
          break;
        }
        returned ??= find(statement, ts.isReturnStatement);
      }
      for (const hook of conditionalHooks(node.body)) found.push(`${file.replace(root, "")}:${at(hook)} ${name} calls a hook conditionally`);
    }
    node.forEachChild(visit);
  };
  visit(source);
  return found;
}

test("no component or hook calls a hook after a return or conditionally in its own body", () => {
  const files = ["app", "modules", "shared", "planning", "service", "extensions", "profiles"].flatMap((dir) => sources(join(root, dir)));
  assert.ok(files.length > 400);
  assert.deepEqual(files.flatMap((file) => lateHooks(file)), []);
});

test("the hook-order check finds a hook after an early return and ignores hooks in nested functions", () => {
  assert.equal(lateHooks("late.tsx", "function Screen() { const a = useState(0); if (a) { return null; } useEffect(() => {}); return a; }").length, 1);
  assert.equal(lateHooks("hook.ts", "export function useThing() { if (x) return 1; const y = React.useRef(0); return y; }").length, 1);
  assert.equal(lateHooks("ok.tsx", "function Screen() { const a = useState(0); const f = () => { return useNothing(); }; function g2() { return 1; } useMemo(g2); if (a) return null; const g = () => useLater(); return f; }").length, 0);
  assert.equal(lateHooks("plain.ts", "function helper() { if (x) return 1; useThing(); }").length, 0);
});

test("the hook-order check finds conditional hooks, including in wrapped and default-exported components", () => {
  assert.equal(lateHooks("if.tsx", "function Screen() { if (x) { useEffect(() => {}); } return null; }").length, 1);
  assert.equal(lateHooks("loop.tsx", "function Screen() { for (const v of xs) useRef(v); return null; }").length, 1);
  assert.equal(lateHooks("ternary.tsx", "function Screen() { const v = x ? useA() : 0; const w = x && useB(); return v + w; }").length, 2);
  assert.equal(lateHooks("memo.tsx", "const Row = memo(() => { if (x) return null; useState(0); return 1; });").length, 1);
  assert.equal(lateHooks("ref.tsx", "export const Field = React.forwardRef((p, r) => { const v = p ? useId() : ''; return v; });").length, 1);
  assert.equal(lateHooks("default.tsx", "export default function () { if (x) return null; useState(0); return 1; }").length, 1);
  assert.equal(lateHooks("arrow.tsx", "export default () => { if (x) useState(0); return 1; };").length, 1);
  assert.equal(lateHooks("chain.tsx", "function Screen() { const end = useService()?.endSession ?? fallback; const v = useMemo(() => (x ? 1 : 2), [x]); return [end, v]; }").length, 0);
});
