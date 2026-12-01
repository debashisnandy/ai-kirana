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
  r.current.messages.slice(1).map((m) => [m.role, m.content]);

beforeEach(() => writeShop(TEST_SHOP));

describe("useChat", () => {
  it("sends the question and shows the reply with its sources", async () => {
    const calls = mockGql({
      sendChatMessage: { id: "m1", content: "14", citedSessionIds: ["s1"] },
    });
    const result = setup();
    act(() => result.current.send("How many?"));
    expect(texts(result)).toEqual([["user", "How many?"]]);
    await waitFor(() =>
      expect(result.current.messages.at(-1)).toMatchObject({
        id: "m1",
        role: "assistant",
        content: "14",
        citedSessionIds: ["s1"],
      }),
    );
    expect(calls[0].variables).toEqual({
      shopId: "shop-9",
      message: "How many?",
    });
  });
  it("keeps every reply when questions overlap", async () => {
    const { pending, reply } = deferred("message");
    mockGql({ sendChatMessage: reply });
    const result = setup();
    act(() => result.current.send("one"));
    act(() => result.current.send("two"));
    await waitFor(() => expect(Object.keys(pending)).toHaveLength(2));
    await act(async () => pending.two({ content: "reply two" }));
    await act(async () => pending.one({ content: "reply one" }));
    await waitFor(() =>
      expect(texts(result).map(([, text]) => text)).toEqual([
        "one",
        "two",
        "reply two",
        "reply one",
      ]),
    );
  });
  it.each([
    ["an empty reply", { sendChatMessage: { content: "" } }],
    ["no reply", { sendChatMessage: null }],
    ["no data", { "*": null }],
  ])("reports %s and adds nothing", async (_, replies) => {
    mockGql(replies);
    const result = setup();
    act(() => result.current.send("hi"));
    await waitFor(() =>
      expect(result.current.error).toBe("Empty reply from server"),
    );
    expect(texts(result)).toEqual([["user", "hi"]]);
  });
  it("reports an earlier question's failure, and clears it on the next send", async () => {
    const { pending, reply } = deferred("message");
    mockGql({ sendChatMessage: reply });
    const result = setup();
    act(() => result.current.send("one"));
    act(() => result.current.send("two"));
    await waitFor(() => expect(Object.keys(pending)).toHaveLength(2));
    await act(async () => pending.one(new Error("boom")));
    await waitFor(() => expect(result.current.error).toBe("boom"));
    act(() => result.current.send("three"));
    expect(result.current.error).toBe("");
  });
  it("typing doesn't re-render sent messages", () => {
    expect(ChatBubble).toMatchObject({ $$typeof: Symbol.for("react.memo") });
  });
});
