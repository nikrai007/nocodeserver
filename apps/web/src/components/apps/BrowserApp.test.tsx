import { afterEach, it, expect } from "vitest";
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { BrowserApp } from "./BrowserApp";
afterEach(cleanup);
it("navigates explicit addresses with an isolated frame and external fallback", () => {
  render(<BrowserApp />);
  fireEvent.change(screen.getByLabelText("Web address"), { target: { value: "example.com" } });
  fireEvent.click(screen.getByRole("button", { name: "Go" }));
  const frame = screen.getByTitle("External web preview");
  expect(frame).toHaveAttribute("src", "https://example.com/");
  expect(frame).toHaveAttribute("sandbox", "allow-scripts allow-forms");
  expect(frame).not.toHaveAttribute("srcdoc");
  expect(screen.getByRole("link", { name: "Open in browser" })).toHaveAttribute(
    "rel",
    "noopener noreferrer",
  );
  fireEvent.change(screen.getByLabelText("Web address"), {
    target: { value: "https://example.org" },
  });
  fireEvent.click(screen.getByRole("button", { name: "Go" }));
  fireEvent.click(screen.getByRole("button", { name: "Previous address" }));
  expect(screen.getByTitle("External web preview")).toHaveAttribute("src", "https://example.com/");
});
