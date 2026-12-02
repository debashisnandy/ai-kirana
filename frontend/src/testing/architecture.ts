import { posix } from "node:path";
import ts from "typescript";

/** What each area may import. Anything not listed is a mistake, new folders included. */
const ALLOWED: Record<string, readonly string[]> = {
  main: ["app", "design", "styles"],
  app: [
    "app",
    "components",
    "ui",
    "features",
    "hooks",
    "lib",
    "utils",
    "design",
  ],
  features: ["components", "ui", "hooks", "lib", "utils", "design"],
  components: ["components", "ui", "hooks", "lib", "utils", "design"],
  ui: ["ui", "utils", "design"],
  hooks: ["hooks", "lib", "utils"],
  lib: ["lib", "graphql", "utils"],
  graphql: ["graphql"],
  utils: ["utils"],
  design: ["design"],
  testing: ["testing", "components", "ui", "lib", "utils"],
  styles: [],
};
const DECLARATIONS = new Set(["vite-env.d.ts"]);

/** The area a src-relative path belongs to, or "" when it belongs to none. */
function areaOf(path: string): string {
  if (/^main(\.tsx)?$/.test(path)) return "main";
  if (/^components\/ui(\/|$)/.test(path)) return "ui";
  const top = path.split("/")[0];
  return top !== "main" && top !== "ui" && top in ALLOWED ? top : "";
}
const featureOf = (path: string) => /^features\/([^/]+)/.exec(path)?.[1];

/** A src-relative path, or null for a package. */
function resolve(file: string, spec: string): string | null {
  if (spec.startsWith("@/")) return posix.normalize(spec.slice(2));
  if (spec.startsWith(".")) return posix.join(posix.dirname(file), spec);
  if (/^(src\/|\/)/.test(spec))
    return posix.normalize(spec.replace(/^\/?src\//, ""));
  return null;
}

// PascalCase, but not a CONSTANT.
const isComponentName = (name: string | undefined) =>
  /^[A-Z]/.test(name ?? "") && !/^[A-Z][A-Z0-9_]+$/.test(name ?? "");

/** Problems in one source file. `file` is relative to src. */
export function checkArchitecture(file: string, source: string): string[] {
  if (DECLARATIONS.has(file)) return [];
  const found: string[] = [];
  const area = areaOf(file);
  if (!area) return [`${file} is outside every known area`];
  if (!/\.tsx?$/.test(file)) found.push("only .ts and .tsx files");
  const route = file.startsWith("app/routes/");
  const tree = ts.createSourceFile(
    file,
    source,
    ts.ScriptTarget.Latest,
    true,
    file.endsWith("x") ? ts.ScriptKind.TSX : ts.ScriptKind.TS,
  );

  function checkImport(spec: string) {
    const path = resolve(file, spec);
    if (path === null) return;
    if (/\.test(\.tsx?)?$/.test(path)) found.push("imports a test");
    const target = areaOf(path);
    const own = featureOf(file);
    const sameFeature = own !== undefined && featureOf(path) === own;
    if (!sameFeature && !ALLOWED[area].includes(target))
      found.push(`${area} may not import ${path}`);
  }
  function hasJsx(node: ts.Node): boolean {
    return (
      ts.isJsxElement(node) ||
      ts.isJsxSelfClosingElement(node) ||
      ts.isJsxFragment(node) ||
      !!ts.forEachChild(node, (n) => hasJsx(n) || undefined)
    );
  }
  function visit(node: ts.Node) {
    if (node.kind === ts.SyntaxKind.AnyKeyword) found.push("uses any");
    if (
      ts.isImportDeclaration(node) &&
      ts.isStringLiteral(node.moduleSpecifier)
    )
      checkImport(node.moduleSpecifier.text);
    if (
      ts.isExportDeclaration(node) &&
      node.moduleSpecifier &&
      !node.isTypeOnly &&
      !(
        node.exportClause &&
        ts.isNamedExports(node.exportClause) &&
        node.exportClause.elements.every((e) => e.isTypeOnly)
      )
    )
      found.push("re-exports another module (barrel)");
    if (ts.isImportTypeNode(node) && ts.isLiteralTypeNode(node.argument))
      if (ts.isStringLiteral(node.argument.literal))
        checkImport(node.argument.literal.text);
    if (ts.isImportEqualsDeclaration(node)) found.push("uses import =");
    if (ts.isCallExpression(node)) {
      const dynamic = node.expression.kind === ts.SyntaxKind.ImportKeyword;
      const require =
        ts.isIdentifier(node.expression) && node.expression.text === "require";
      const glob = /^import\.meta\.glob/.test(node.expression.getText(tree));
      const [arg] = node.arguments;
      if ((dynamic || require) && arg && ts.isStringLiteralLike(arg))
        checkImport(arg.text);
      else if (dynamic || require || glob)
        found.push("imports something that can't be checked");
    }
    if (ts.isIdentifier(node) && node.text === "MOCK_SHOP")
      if (
        ![
          "lib/mock.ts",
          "lib/session/stored-shop.ts",
          "lib/session/session-provider.tsx",
        ].includes(file)
      )
        found.push("uses MOCK_SHOP");
    if (
      ts.isStringLiteralLike(node) &&
      node.text === "shop-1" &&
      !["lib/mock.ts", "testing/architecture.ts"].includes(file)
    )
      found.push("hard-codes a shop id");
    ts.forEachChild(node, visit);
  }
  visit(tree);

  // `export { X }` of something imported is a barrel too. lib/api hands the operation
  // strings to features, which may not import graphql/.
  const imported = new Set<string>();
  for (const s of tree.statements)
    if (ts.isImportDeclaration(s)) {
      const clause = s.importClause;
      if (clause?.name) imported.add(clause.name.text);
      const bindings = clause?.namedBindings;
      if (bindings && ts.isNamedImports(bindings))
        bindings.elements.forEach((e) => imported.add(e.name.text));
      else if (bindings) imported.add(bindings.name.text);
    }
  for (const s of tree.statements)
    if (ts.isExportDeclaration(s) && s.exportClause && !s.moduleSpecifier)
      if (ts.isNamedExports(s.exportClause) && file !== "lib/api.ts")
        for (const e of s.exportClause.elements)
          if (imported.has((e.propertyName ?? e.name).text))
            found.push("re-exports an import (barrel)");
  if (/@ts-(nocheck|ignore|expect-error)/.test(source) && area !== "testing")
    found.push("turns type checking off");

  // Components: PascalCase functions in a .tsx file, whatever they return.
  const unwrap = (node: ts.Expression): ts.Expression =>
    ts.isAsExpression(node) ||
    ts.isSatisfiesExpression(node) ||
    ts.isParenthesizedExpression(node) ||
    ts.isNonNullExpression(node)
      ? unwrap(node.expression)
      : node;
  const isFunction = (node: ts.Expression): boolean => {
    const e = unwrap(node);
    if (ts.isFunctionExpression(e) || ts.isArrowFunction(e)) return true;
    if (!ts.isCallExpression(e)) return false;
    // Only HOC wrappers that turn a render function into a component count.
    // lazy(() => import()), createContext(fn), useMemo(fn) etc. do not.
    const callee = ts.isPropertyAccessExpression(e.expression)
      ? e.expression.name.text
      : ts.isIdentifier(e.expression)
        ? e.expression.text
        : "";
    return (
      (callee === "memo" || callee === "forwardRef") &&
      e.arguments.some(isFunction)
    );
  };
  const paramsOf = (node: ts.Node): number => {
    if (ts.isFunctionLike(node)) return node.parameters.length;
    if (ts.isExpression(node) && unwrap(node) !== node)
      return paramsOf(unwrap(node));
    if (ts.isCallExpression(node))
      return Math.max(0, ...node.arguments.map(paramsOf));
    return 0;
  };
  const components: { name: string; params: number }[] = [];
  function findComponents(node: ts.Node, depth: number) {
    const add = (name: string, body: ts.Node) => {
      if (depth) found.push(`${name} is defined inside another function`);
      else components.push({ name, params: paramsOf(body) });
    };
    if (
      ts.isClassDeclaration(node) &&
      isComponentName(node.name?.text) &&
      hasJsx(node)
    ) {
      // An error boundary is the one allowed class component.
      const extendsComponent = (node.heritageClauses ?? []).some(
        (h) =>
          h.token === ts.SyntaxKind.ExtendsKeyword &&
          h.types.some((t) =>
            /(^|\.)(Pure)?Component$/.test(t.expression.getText(tree)),
          ),
      );
      const isBoundary =
        extendsComponent &&
        node.members.some(
          (m) =>
            (ts.isMethodDeclaration(m) || ts.isGetAccessorDeclaration(m)) &&
            (m.name?.getText(tree) === "getDerivedStateFromError" ||
              m.name?.getText(tree) === "componentDidCatch"),
        );
      if (!isBoundary) found.push("class component");
    }
    if (ts.isFunctionDeclaration(node) && isComponentName(node.name?.text))
      add(node.name?.text ?? "", node);
    if (ts.isVariableDeclaration(node) && node.initializer)
      if (
        isComponentName(node.name.getText(tree)) &&
        isFunction(node.initializer)
      )
        add(node.name.getText(tree), node.initializer);
    if (ts.isExportAssignment(node) && isFunction(node.expression))
      add("default", node.expression);
    const inside = depth + (ts.isFunctionLike(node) ? 1 : 0);
    ts.forEachChild(node, (n) => findComponents(n, inside));
  }
  if (file.endsWith(".tsx")) findComponents(tree, 0);
  if (components.length > 1)
    found.push(
      `${components.length} components: ${components.map((c) => c.name).join(", ")}`,
    );
  if (route) {
    if (components.length !== 1 || !components[0].name.endsWith("Route"))
      found.push("a route file holds one <Name>Route component");
    else if (components[0].params > 0) found.push("a page takes no props");
  }
  return found;
}
