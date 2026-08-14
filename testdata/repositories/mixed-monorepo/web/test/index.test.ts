import { expect, it } from "vitest";
import { appName } from "../src/index.js";

it("has the expected app name", () => expect(appName).toBe("web"));
