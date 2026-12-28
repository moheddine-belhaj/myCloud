import { describe, expect, it } from "vitest";
import {
  appUrl,
  checkCode,
  checkEmail,
  checkPassword,
  checkProject,
  checkRepo,
  checkUsername,
} from "./rules";

describe("auth rules", () => {
  it("follows the backend name rule", () => {
    expect(checkUsername("moheddine")).toBeNull();
    expect(checkUsername("Mo")).not.toBeNull();
    expect(checkUsername("1abc")).not.toBeNull();
    expect(checkUsername("admin")).toMatch(/reserved/);
    expect(checkProject("api")).toMatch(/reserved/);
    expect(checkProject("hello")).toBeNull();
  });

  it("checks email, password and repo", () => {
    expect(checkEmail("you@example.com")).toBeNull();
    expect(checkEmail("you@")).not.toBeNull();
    expect(checkPassword("short")).not.toBeNull();
    expect(checkPassword("a".repeat(12))).toBeNull();
    expect(checkPassword("a".repeat(129))).not.toBeNull();
    expect(checkRepo("")).toBeNull();
    expect(checkRepo("https://github.com/you/hello.git")).toBeNull();
    expect(checkRepo("https://gitlab.com/you/hello")).not.toBeNull();
  });

  it("checks 2FA and recovery codes", () => {
    expect(checkCode("123 456", false)).toBeNull();
    expect(checkCode("12345", false)).not.toBeNull();
    expect(checkCode("abcdefghijk234567".slice(0, 16), true)).toBeNull();
    expect(checkCode("123456", true)).not.toBeNull();
  });

  it("builds the app URL like the platform", () => {
    expect(appUrl("hello", "you")).toBe("https://hello-you.mohedine.dev");
  });
});

import { suggestStack } from "./stacks";

describe("suggestStack", () => {
  it("suggests a setup from the description", () => {
    expect(suggestStack("A small blog with Next.js")).toBe("next");
    expect(suggestStack("Users log in and save their orders")).toBe("node-pg");
    expect(suggestStack("A Telegram bot")).toBe("node");
    expect(suggestStack("Written in Go")).toBe("other");
    expect(suggestStack("something")).toBeNull();
  });
});
