/**
 * Auth event tests. Protects: a 401 anywhere reaches the session so the
 * auth gate shows Login. Must never: touch the network.
 */
import { emitUnauthenticated, onUnauthenticated } from "./authEvents";

describe("auth events", () => {
  it("notifies subscribers until they unsubscribe", () => {
    const calls: string[] = [];
    const off = onUnauthenticated(() => calls.push("a"));
    emitUnauthenticated();
    off();
    emitUnauthenticated();
    expect(calls).toEqual(["a"]);
  });

  it("a throwing listener does not stop the others", () => {
    const err = jest
      .spyOn(console, "error")
      .mockImplementation(() => undefined);
    const calls: string[] = [];
    const offA = onUnauthenticated(() => {
      throw new Error("boom");
    });
    const offB = onUnauthenticated(() => calls.push("b"));
    emitUnauthenticated();
    expect(calls).toEqual(["b"]);
    expect(err).toHaveBeenCalled();
    offA();
    offB();
    err.mockRestore();
  });
});
