import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { Button, Input, StatusPill, phases } from "./index";

describe("Button", () => {
  it("is a button of type button by default", () => {
    render(<Button>Go</Button>);
    expect(screen.getByRole("button", { name: "Go" })).toHaveProperty("type", "button");
  });

  it("is a link when it has an href", () => {
    render(<Button href="/login">Sign in</Button>);
    expect(screen.getByRole("link", { name: "Sign in" }).getAttribute("href")).toBe("/login");
  });
});

describe("Input", () => {
  it("links the label and the error for screen readers", () => {
    render(<Input label="Username" error="Too short" />);
    const input = screen.getByLabelText("Username");
    expect(input.getAttribute("aria-invalid")).toBe("true");
    const note = document.getElementById(input.getAttribute("aria-describedby") ?? "");
    expect(note?.textContent).toBe("Too short");
  });

  it("has no error state without an error", () => {
    render(<Input label="Email" hint="We never share it." />);
    expect(screen.getByLabelText("Email").getAttribute("aria-invalid")).toBeNull();
  });
});

describe("StatusPill", () => {
  it.each(phases)("shows %s as text, not only as a colour", (phase) => {
    render(<StatusPill phase={phase} />);
    expect(screen.getByRole("status").textContent).toBe(phase);
  });

  it("pulses only while work is in progress", () => {
    const { container } = render(
      <>
        <StatusPill phase="building" />
        <StatusPill phase="running" />
      </>,
    );
    const dots = container.querySelectorAll("[aria-hidden]");
    expect(dots[0]?.className).toContain("animate-pulse-soft");
    expect(dots[1]?.className).not.toContain("animate-pulse-soft");
  });
});
