import { act, renderHook, waitFor } from "@testing-library/react";
import { beforeEach, describe, expect, it } from "vitest";
import { writeShop } from "@/lib/session/stored-shop";
import { deferred, mockGql } from "@/testing/mock-gql";
import { TEST_SHOP } from "@/testing/render-page";
import { TestProvider } from "@/testing/test-provider";
import { ChatBubble } from "../components/chat-bubble";
import { useChat } from "./use-chat";

const setup = () => renderHook(useChat, { wrapper: TestProvider }).result;
const texts = (r: ReturnType<typeof setup>) =>
  r.current.messages.map((m) => [m.role, m.content]);
const old = (id: string, role: string, content: string) => ({
  id,
  role,
  content,
  createdAt: "2026-12-01T10:00:00Z",
});

beforeEach(() => writeShop(TEST_SHOP));

describe("useChat", () => {
  it("starts from the stored history, never an invented one", async () => {
    mockGql({
      chatHistory: [
        old("h1", "user", "Earlier?"),
        old("h2", "assistant", "Yes."),
      ],
    });
    const result = setup();
    expect(result.current.isLoading).toBe(true);
    await waitFor(() => expect(result.current.isLoading).toBe(false));
    expect(texts(result)).toEqual([
      ["user", "Earlier?"],
      ["assistant", "Yes."],
    ]);
    expect(result.current.messages.every((m) => !m.isNew)).toBe(true);
  });

  it("an empty or failed history is empty", async () => {
    mockGql({ chatHistory: new Error("down") });
    const result = setup();
    await waitFor(() => expect(result.current.historyError).toBeTruthy());
    expect(result.current.messages).toEqual([]);
  });

  it("sends the question and shows the reply with its sources, after the history", async () => {
    const calls = mockGql({
      chatHistory: [old("h1", "user", "Earlier?")],
      sendChatMessage: { id: "m1", content: "14", citedSessionIds: ["s1"] },
    });
    const result = setup();
    await waitFor(() => expect(result.current.isLoading).toBe(false));
    act(() => result.current.send("How many?"));
    expect(result.current.waiting).toBe(1);
    expect(texts(result)).toEqual([
      ["user", "Earlier?"],
      ["user", "How many?"],
    ]);
    await waitFor(() =>
      expect(result.current.messages.at(-1)).toMatchObject({
        id: "m1",
        role: "assistant",
        content: "14",
        citedSessionIds: ["s1"],
        isNew: true,
      }),
    );
    expect(result.current.waiting).toBe(0);
    expect(calls.find((c) => c.field === "sendChatMessage")?.variables).toEqual(
      {
        shopId: "shop-9",
        message: "How many?",
      },
    );
  });

  it("keeps every reply when questions overlap", async () => {
    const { pending, reply } = deferred("message");
    mockGql({ chatHistory: [], sendChatMessage: reply });
    const result = setup();
    await waitFor(() => expect(result.current.isLoading).toBe(false));
    act(() => result.current.send("one"));
    act(() => result.current.send("two"));
    await waitFor(() => expect(Object.keys(pending)).toHaveLength(2));
    expect(result.current.waiting).toBe(2);
    await act(async () => pending.two({ content: "reply two" }));
    await act(async () => pending.one({ content: "reply one" }));
    await waitFor(() =>
      expect(texts(result).map(([, text]) => text)).toEqual([
        // Each answer sits right after its own question.
        "one",
        "reply one",
        "two",
        "reply two",
      ]),
    );
    expect(result.current.waiting).toBe(0);
  });

  it.each([
    ["an empty reply", { sendChatMessage: { content: "" } }],
    ["no reply", { sendChatMessage: null }],
  ])(
    "marks the question unanswered after %s, and adds nothing",
    async (_, replies) => {
      mockGql({ chatHistory: [], ...replies });
      const result = setup();
      await waitFor(() => expect(result.current.isLoading).toBe(false));
      act(() => result.current.send("hi"));
      await waitFor(() =>
        expect(result.current.error).toBe(
          "Chat failed. No answer was generated. Empty reply from server",
        ),
      );
      expect(texts(result)).toEqual([["user", "hi"]]);
      expect(result.current.messages[0].failed).toBe(true);
      expect(result.current.waiting).toBe(0);
    },
  );

  it("reports an earlier question's failure, and clears it on the next send", async () => {
    const { pending, reply } = deferred("message");
    mockGql({ chatHistory: [], sendChatMessage: reply });
    const result = setup();
    await waitFor(() => expect(result.current.isLoading).toBe(false));
    act(() => result.current.send("one"));
    act(() => result.current.send("two"));
    await waitFor(() => expect(Object.keys(pending)).toHaveLength(2));
    await act(async () => pending.one(new Error("boom")));
    await waitFor(() =>
      expect(result.current.error).toBe(
        "Chat failed. No answer was generated. boom",
      ),
    );
    expect(
      result.current.messages.find((m) => m.content === "one")?.failed,
    ).toBe(true);
    act(() => result.current.send("three"));
    expect(result.current.error).toBe("");
  });

  it("typing doesn't re-render sent messages", () => {
    expect(ChatBubble).toMatchObject({ $$typeof: Symbol.for("react.memo") });
  });
});
