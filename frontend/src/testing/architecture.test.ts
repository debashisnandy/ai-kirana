import { readFileSync, readdirSync } from "node:fs";
import { join } from "node:path";
import { fileURLToPath } from "node:url";
import { describe, expect, it } from "vitest";
import { checkArchitecture } from "./architecture";

const SRC = fileURLToPath(new URL("..", import.meta.url));
const files = readdirSync(SRC, { recursive: true, encoding: "utf8" })
  .map((f) => f.replaceAll("\\", "/"))
  .filter((f) => /\.[cm]?[jt]sx?$/.test(f) && !/\.test\.tsx?$/.test(f));

describe("architecture", () => {
  it.each(files)("%s", (file) => {
    expect(
      checkArchitecture(file, readFileSync(join(SRC, file), "utf8")),
    ).toEqual([]);
  });
});

describe("architecture check: imports it rejects", () => {
  it.each([
    ["lib/x.ts", 'import { App } from "@/app";'],
    ["lib/x.ts", "import { App } from '../app';"],
    ["lib/x.ts", 'import{App}from"../app/index";'],
    ["lib/x.ts", 'import "@/app/router";'],
    ["lib/x.ts", 'import { x } from "@/lib/../features/khata/api/get-ledger";'],
    ["lib/x.ts", 'const p = import("@/components/link/link");'],
    ["lib/x.ts", "const p = import(`@/app`);"],
    ["lib/x.ts", "const p = import(name);"],
    ["lib/x.ts", 'type X = import("@/app/nav").X;'],
    ["lib/x.ts", 'const a = require("../app");'],
    ["lib/x.ts", 'import a = require("../app");'],
    ["lib/x.ts", 'const m = import.meta.glob("../app/*");'],
    ["lib/x.ts", 'import { x } from "/src/app";'],
    ["lib/x.ts", 'import { mockGql } from "@/testing/mock-gql";'],
    [
      "features/khata/x.ts",
      'import { x } from "@/features/chat/hooks/use-chat";',
    ],
    ["features/khata/x.ts", 'import { x } from "../chat/hooks/use-chat";'],
    ["features/khata/x.ts", 'import { x } from "@/features/khatabook/x";'],
    ["features/khata/x.ts", 'import { OPS } from "@/graphql/operations";'],
    ["features/khata/x.ts", 'import { x } from "@/testing/mock-gql";'],
    [
      "components/link/x.ts",
      'import { x } from "@/features/chat/hooks/use-chat";',
    ],
    ["components/ui/x/x.ts", 'import { t } from "@/lib/i18n";'],
    ["components/ui/x/x.ts", 'import { Link } from "@/components/link/link";'],
    ["components/ui/x/x.ts", 'import { Link } from "../../link/link";'],
    ["graphql/x.ts", 'import { x } from "@/features/chat/hooks/use-chat";'],
    ["app/x.ts", 'import { x } from "@/testing/mock-gql";'],
    ["app/x.ts", 'export { x } from "./router";'],
    ["app/x.ts", 'export * from "./router";'],
    ["widgets/x.ts", "export const x = 1;"],
    ["app/x.ts", 'import { x } from "@/widgets/x";'],
    ["app/x.ts", 'import { x } from "./nav"; export { x };'],
    ["app/x.ts", 'import x from "./nav"; export { x as y };'],
    ["lib/x.ts", 'import { x } from "./helpers.test";'],
    ["lib/x.ts", "// @ts-nocheck"],
    ["lib/x.mts", "export const x = 1;"],
    ["lib/x.js", "export const x = 1;"],
  ])("%s: %s", (file, source) => {
    expect(checkArchitecture(file, source)).not.toEqual([]);
  });
});

describe("architecture check: any", () => {
  it.each([
    "let x: any;",
    "const f = (): any => 1;",
    "const f = (x: any) => x;",
    "type A = any;",
    "type A = any[];",
    "type A = readonly any[];",
    "type A = [any];",
    "type A = (any);",
    "type A = X & any;",
    "type F<T = any> = T;",
    "type F<T extends any> = T;",
    "const x = y as any;",
    "const x = y as\nany;",
    "const x = y satisfies any;",
    "const x = <any>y;",
    "const x = gql<any>(q);",
    "type A = Promise<any>;",
    "type A = () => any;",
  ])("rejects %s", (source) => {
    expect(checkArchitecture("lib/x.ts", source)).toContain("uses any");
  });
  it.each(["// any: any", 'const any = "any";', "const x = list.any(y);"])(
    "accepts %s",
    (source) => {
      expect(checkArchitecture("lib/x.ts", source)).toEqual([]);
    },
  );
});

describe("architecture check: components and pages", () => {
  const page = "app/routes/x.tsx";
  it.each([
    [
      "components/x/x.tsx",
      "export function Aa() { return <a/>; } export function Bb() { return null; }",
    ],
    [
      "components/x/x.tsx",
      "export const Aa = () => <a/>; const Bb = ({ children }: P) => children;",
    ],
    [
      "components/x/x.tsx",
      "const Aa = (() => <a/>) as FC; export const Bb = (() => <b/>) satisfies FC;",
    ],
    [
      "components/x/x.tsx",
      "export function Aa() { function Bb() { return <b/>; } return <Bb/>; }",
    ],
    [
      "components/x/x.tsx",
      "export function Aa() { const Bb = memo(() => null); return <Bb/>; }",
    ],
    [
      "app/routes/x.tsx",
      "export class XRoute extends Component<P> { render() { return <a/>; } }",
    ],
    [
      "components/x/x.tsx",
      "export function Aa() { return <a/>; } function Bb() { return <b/>; }",
    ],
    [
      "components/x/x.tsx",
      "const Aa = () => <a/>; export const Bb = memo(() => <b/>);",
    ],
    [
      "components/x/x.tsx",
      "class Aa { render() { return <a/>; } } export const Bb = () => <></>;",
    ],
    ["components/x/x.tsx", "const Aa = () => <a/>; export default () => <b/>;"],
    [page, "export function XRoute(props: P) { return <a/>; }"],
    [page, "export const XRoute = ({ a }: P) => <a/>;"],
    [
      page,
      "export const XRoute = memo(function X({ a }: P) { return <a/>; });",
    ],
    [page, "export function Page() { return <a/>; }"],
    [page, "export const x = 1;"],
    [
      page,
      "export function XRoute() { return <a/>; } export const Extra = () => <b/>;",
    ],
    [
      page,
      'import { MOCK_SHOP } from "@/lib/mock"; export function XRoute() { return <a/>; }',
    ],
    ["features/x/y.ts", 'const id = "shop-1";'],
    ["features/x/y.ts", "const id = `shop-1`;"],
  ])("rejects in %s: %s", (file, source) => {
    expect(checkArchitecture(file, source)).not.toEqual([]);
  });
  it.each([
    [page, "export function XRoute() { return <a/>; }"],
    [
      "components/x/x.tsx",
      "const ICONS = { a: <a/> }; export function Aa() { return <a/>; }",
    ],
    [
      "components/x/x.tsx",
      "const row = (x: X) => <li/>; export const Aa = memo(function Aa() { return <a/>; });",
    ],
    [
      "features/khata/x.ts",
      'import { x } from "../khata/y"; import { z } from "@/features/khata/z";',
    ],
    [
      "app/x.tsx",
      'import { useQuery } from "@tanstack/react-query"; const L = lazy(() => import("./gallery"));',
    ],
    // Phase 2 leftovers: five false positives that must be accepted.
    [
      "app/x.tsx",
      'export function Aa() { return <a/>; } const L = lazy(() => import("./gallery"));',
    ],
    [
      "components/x/x.tsx",
      "const Ctx = createContext(() => {}); export function Aa() { return <a/>; }",
    ],
    [
      "components/x/x.tsx",
      "const Total = useMemo(() => 42, []); export function Aa() { return <a/>; }",
    ],
    ["lib/x.ts", 'export type { Foo } from "./foo";'],
    ["lib/x.ts", 'export { type Foo } from "./foo";'],
    [
      "components/x/x.tsx",
      "export class Aa extends Component { static getDerivedStateFromError() { return {}; } componentDidCatch() {} render() { return <a/>; } }",
    ],
    [
      "components/x/x.tsx",
      "export class Aa extends PureComponent { componentDidCatch() {} render() { return <a/>; } }",
    ],
  ])("accepts in %s: %s", (file, source) => {
    expect(checkArchitecture(file, source)).toEqual([]);
  });
  it.each([
    ["app/x.ts", 'export { value } from "./router";'],
    ["lib/x.ts", 'export { type Foo, value } from "./foo";'],
    [
      "components/x/x.tsx",
      "export class Aa extends Component { render() { return <a/>; } }",
    ],
    [
      "components/x/x.tsx",
      "export class Aa { static getDerivedStateFromError() { return {}; } render() { return <a/>; } }",
    ],
    [
      "components/x/x.tsx",
      "export function Aa() { return <a/>; } export const Bb = memo(() => <b/>);",
    ],
  ])("still rejects in %s: %s", (file, source) => {
    expect(checkArchitecture(file, source)).not.toEqual([]);
  });
});
