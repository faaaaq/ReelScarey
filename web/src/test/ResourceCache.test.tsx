import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { MemoryRouter } from "react-router-dom";
import { expect, it, vi } from "vitest";
import { AuthGate, useAuth } from "../auth";
import { api, uploadImportFile, type Session } from "../api";
import { useResource } from "../useResource";

const adminSession: Session = {
  username: "testadmin",
  csrf_token: "test-csrf",
  expires_at: 9999999999,
  role: "admin",
  account_id: 1,
  access: ["requests", "music_player", "subsonic"],
};

function Resource({ path }: { path: string }) {
  const { data, loading } = useResource<{ value: number }>(path);
  if (loading) return <p>loading</p>;
  return <p>{data ? `value ${data.value}` : "empty"}</p>;
}

function SignOutButton() {
  const { signOut } = useAuth();
  return (
    <button type="button" onClick={() => void signOut()}>
      sign out
    </button>
  );
}

it("drops cached reads after a successful mutation", async () => {
  let value = 1;
  const fetchMock = vi.fn(async (url: string, options?: RequestInit) => {
    if (url.endsWith("/thing")) return Response.json({ value });
    if (url.endsWith("/mutate") && options?.method === "POST") {
      value = 2;
      return new Response(null, { status: 204 });
    }
    return Response.json({});
  });
  vi.stubGlobal("fetch", fetchMock);

  const first = render(<Resource path="/thing" />);
  expect(await screen.findByText("value 1")).toBeVisible();
  first.unmount();

  await api("/mutate", { method: "POST", body: "{}" });

  render(<Resource path="/thing" />);
  expect(await screen.findByText("value 2")).toBeVisible();
  expect(
    fetchMock.mock.calls.filter(([url]) => String(url).endsWith("/thing")),
  ).toHaveLength(2);
});

it("refetches instead of showing a read that resolves after a mutation", async () => {
  let slowCalls = 0;
  let value = 1;
  let resolveFirstRead: ((response: Response) => void) | undefined;
  const fetchMock = vi.fn((url: string, options?: RequestInit) => {
    if (url.endsWith("/slow")) {
      slowCalls += 1;
      if (slowCalls === 1) {
        return new Promise<Response>((resolve) => {
          resolveFirstRead = resolve;
        });
      }
      return Promise.resolve(Response.json({ value }));
    }
    if (url.endsWith("/mutate") && options?.method === "POST") {
      value = 2;
      return Promise.resolve(new Response(null, { status: 204 }));
    }
    return Promise.resolve(Response.json({}));
  });
  vi.stubGlobal("fetch", fetchMock);

  render(<Resource path="/slow" />);
  await waitFor(() => expect(slowCalls).toBe(1));

  // The read started before this write. Its older value is discarded and the
  // hook refetches the now-current data instead of painting the stale result.
  await api("/mutate", { method: "POST", body: "{}" });
  resolveFirstRead?.(Response.json({ value: 1 }));
  expect(await screen.findByText("value 2")).toBeVisible();
  expect(screen.queryByText("value 1")).not.toBeInTheDocument();
  expect(slowCalls).toBe(2);
});

it("invalidates cached reads after a successful browser upload", async () => {
  let value = 1;
  const fetchMock = vi.fn(async (url: string) => {
    if (url.endsWith("/uploaded")) return Response.json({ value });
    return Response.json({});
  });
  vi.stubGlobal("fetch", fetchMock);

  const first = render(<Resource path="/uploaded" />);
  expect(await screen.findByText("value 1")).toBeVisible();
  first.unmount();

  class FakeXHR {
    status = 201;
    responseText = JSON.stringify({ queued: true });
    upload = { onprogress: undefined as unknown };
    onload: (() => void) | undefined;
    onerror: (() => void) | undefined;
    open = vi.fn();
    setRequestHeader = vi.fn();
    send = vi.fn(() => this.onload?.());
  }
  vi.stubGlobal("XMLHttpRequest", FakeXHR as unknown as typeof XMLHttpRequest);

  value = 2;
  await uploadImportFile({
    kind: "movie",
    mediaID: 1,
    name: "Movie.mkv",
    file: new File(["video"], "Movie.mkv"),
  });

  render(<Resource path="/uploaded" />);
  expect(await screen.findByText("value 2")).toBeVisible();
  expect(
    fetchMock.mock.calls.filter(([url]) => String(url).endsWith("/uploaded")),
  ).toHaveLength(2);
});

it("clears cached reads when the user signs out", async () => {
  const user = userEvent.setup();
  let authenticated = true;
  let reads = 0;
  const fetchMock = vi.fn(async (url: string) => {
    if (url.endsWith("/auth/session"))
      return Response.json({
        setup_required: false,
        authenticated,
        session: authenticated ? adminSession : undefined,
      });
    if (url.endsWith("/auth/logout")) {
      authenticated = false;
      return new Response(null, { status: 204 });
    }
    if (url.endsWith("/cached")) {
      reads += 1;
      return Response.json({ value: reads });
    }
    return Response.json({});
  });
  vi.stubGlobal("fetch", fetchMock);

  const first = render(
    <MemoryRouter>
      <AuthGate>
        <SignOutButton />
        <Resource path="/cached" />
      </AuthGate>
    </MemoryRouter>,
  );
  expect(await screen.findByText("value 1")).toBeVisible();

  await user.click(screen.getByRole("button", { name: "sign out" }));
  expect(await screen.findByRole("heading", { name: "Sign in" })).toBeVisible();
  first.unmount();

  render(<Resource path="/cached" />);
  expect(await screen.findByText("value 2")).toBeVisible();
  expect(reads).toBe(2);
});
