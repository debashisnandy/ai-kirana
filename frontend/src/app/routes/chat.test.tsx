import { fireEvent, screen, waitFor } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { mockGql } from "@/testing/mock-gql";
import { renderPage } from "@/testing/render-page";
import { ChatRoute } from "./chat";

const box = () => screen.getByRole<HTMLInputElement>("textbox");
const send = () =>
  fireEvent.click(screen.getByRole("button", { name: "Send" }));
const type = (value: string) => fireEvent.change(box(), { target: { value } });

describe("ChatRoute", () => {
  it("sends the question, clears the box and shows the cited reply", async () => {
    mockGql({
      sendChatMessage: { content: "Fourteen", citedSessionIds: ["s1"] },
    });
    renderPage(<ChatRoute />);
    type("How many?");
    send();
    expect(box().value).toBe("");
    expect(screen.getByText("How many?")).toBeTruthy();
    const reply = await screen.findByText(/Fourteen/);
    expect(reply.textContent).toContain("Sources: s1");
  });
  it("ignores a blank question", async () => {
    const calls = mockGql({ sendChatMessage: { content: "Hi" } });
    renderPage(<ChatRoute />);
    type("   ");
    send();
    // A real question after it proves the blank one was never queued.
    type("real");
    send();
    await screen.findByText("Hi");
    expect(calls.map((c) => c.variables.message)).toEqual(["real"]);
  });
  it("doesn't reload the page", () => {
    mockGql({});
    renderPage(<ChatRoute />);
    const form = box().closest("form");
    expect(form && fireEvent.submit(form)).toBe(false);
  });
  it("a suggestion fills the box", () => {
    mockGql({});
    renderPage(<ChatRoute />);
    fireEvent.click(
      screen.getByRole("button", { name: "Who has khata dues?" }),
    );
    expect(box().value).toBe("Who has khata dues?");
  });
  it("reports a failure", async () => {
    mockGql({ sendChatMessage: new Error("boom") });
    renderPage(<ChatRoute />);
    type("Hi");
    send();
    await waitFor(() =>
      expect(document.body.textContent).toContain(
        "Chat failed. No answer was generated. boom",
      ),
    );
  });
});
