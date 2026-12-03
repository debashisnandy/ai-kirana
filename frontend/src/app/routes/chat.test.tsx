import { fireEvent, screen, waitFor, within } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { mockGql } from "@/testing/mock-gql";
import { renderPage } from "@/testing/render-page";
import { ChatRoute } from "./chat";

const box = () =>
  screen.getByRole<HTMLInputElement>("textbox", { name: "Your question" });
const send = () =>
  fireEvent.click(screen.getByRole("button", { name: "Send" }));
const type = (value: string) => fireEvent.change(box(), { target: { value } });
const never = () => new Promise(() => {});
const log = () => screen.getByRole("log", { name: "Conversation" });

describe("ChatRoute", () => {
  it("sends the question, clears the box and shows the cited reply", async () => {
    mockGql({
      chatHistory: [],
      sendChatMessage: { content: "Fourteen", citedSessionIds: ["s1"] },
    });
    renderPage(<ChatRoute />);
    await screen.findByText(/No questions yet/);
    type("How many?");
    send();
    expect(box().value).toBe("");
    expect(within(log()).getByText("How many?")).toBeTruthy();
    const reply = (await screen.findByText("Fourteen")).closest(
      "li",
    ) as HTMLElement;
    expect(reply.textContent).toContain("Sources: s1");
    // Motion #4: new bubbles enter.
    expect(reply.hasAttribute("data-enter")).toBe(true);
  });

  it("shows the stored history without motion, and no invented messages", async () => {
    mockGql({
      chatHistory: [
        { id: "h1", role: "user", content: "Old question", createdAt: "" },
        {
          id: "h2",
          role: "assistant",
          content: "Old answer",
          citedSessionIds: [],
          createdAt: "",
        },
      ],
    });
    renderPage(<ChatRoute />);
    const old = (await screen.findByText("Old answer")).closest(
      "li",
    ) as HTMLElement;
    expect(old.hasAttribute("data-enter")).toBe(false);
    expect(within(log()).getAllByRole("listitem")).toHaveLength(2);
  });

  it("a pending bubble holds the reply's place while the answer is on its way", async () => {
    mockGql({ chatHistory: [], sendChatMessage: never });
    renderPage(<ChatRoute />);
    await screen.findByText(/No questions yet/);
    type("Hi");
    send();
    expect(
      within(log()).getByRole("status", { name: "Thinking…" }),
    ).toBeTruthy();
  });

  it("shows a skeleton while the history loads", () => {
    mockGql({ chatHistory: never });
    renderPage(<ChatRoute />);
    expect(
      screen.getByRole("status", { name: "Loading the conversation" }),
    ).toBeTruthy();
  });

  it("says when earlier messages could not load, and still lets the owner ask", async () => {
    mockGql({
      chatHistory: new Error("down"),
      sendChatMessage: { content: "Hello" },
    });
    renderPage(<ChatRoute />);
    expect(
      await screen.findByText(/Could not load earlier messages: down/),
    ).toBeTruthy();
    type("Hi");
    send();
    expect(await screen.findByText("Hello")).toBeTruthy();
  });

  it("ignores a blank question", async () => {
    const calls = mockGql({
      chatHistory: [],
      sendChatMessage: { content: "Hi" },
    });
    renderPage(<ChatRoute />);
    type("   ");
    send();
    // A real question after it proves the blank one was never queued.
    type("real");
    send();
    await screen.findByText("Hi");
    expect(
      calls
        .filter((c) => c.field === "sendChatMessage")
        .map((c) => c.variables.message),
    ).toEqual(["real"]);
  });

  it("doesn't reload the page", () => {
    mockGql({ chatHistory: [] });
    renderPage(<ChatRoute />);
    const form = box().closest("form");
    expect(form && fireEvent.submit(form)).toBe(false);
  });

  it("a suggestion fills the box and focuses it", () => {
    mockGql({ chatHistory: [] });
    renderPage(<ChatRoute />);
    fireEvent.click(
      screen.getByRole("button", { name: "Who has khata dues?" }),
    );
    expect(box().value).toBe("Who has khata dues?");
    expect(document.activeElement).toBe(box());
  });

  it("shows one inline error, replaced by the next send, and no toasts over Send", async () => {
    const replies: Record<string, unknown> = {
      chatHistory: [],
      sendChatMessage: new Error("boom"),
    };
    mockGql(replies);
    renderPage(<ChatRoute />);
    await screen.findByText(/No questions yet/);
    type("one");
    send();
    type("two");
    send();
    await waitFor(() =>
      expect(screen.getAllByText("No answer")).toHaveLength(2),
    );
    expect(screen.getAllByRole("alert")).toHaveLength(1);
    expect(
      screen.getByRole("region", { name: "Notifications" }).textContent,
    ).toBe("");
    replies.sendChatMessage = { content: "fine" };
    type("three");
    send();
    await screen.findByText("fine");
    expect(screen.queryByRole("alert")).toBeNull();
    expect(
      screen.getByRole("region", { name: "Notifications" }).textContent,
    ).toBe("");
  });

  it("reports a failure and marks the question unanswered", async () => {
    mockGql({ chatHistory: [], sendChatMessage: new Error("boom") });
    renderPage(<ChatRoute />);
    await screen.findByText(/No questions yet/);
    type("Hi");
    send();
    await waitFor(() =>
      expect(document.body.textContent).toContain(
        "Chat failed. No answer was generated. boom",
      ),
    );
    const question = within(log()).getByText("Hi").closest("li") as HTMLElement;
    expect(question.textContent).toContain("No answer");
  });
});
