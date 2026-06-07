import { describe, expect, it } from "vitest";

import { ApiError, parseApiError } from "@/api/errors";

describe("parseApiError", () => {
  it("parses structured nested error envelopes", async () => {
    const res = new Response(
      JSON.stringify({
        error: {
          code: "FAILED_PRECONDITION",
          message: "invalid provider params",
        },
      }),
      {
        status: 422,
        statusText: "Unprocessable Entity",
        headers: { "Content-Type": "application/json" },
      },
    );

    const err = await parseApiError(res);

    expect(err).toBeInstanceOf(ApiError);
    expect(err.code).toBe("FAILED_PRECONDITION");
    expect(err.message).toBe("invalid provider params");
  });

  it("falls back to string error payloads", async () => {
    const res = new Response(JSON.stringify({ error: "plain failure" }), {
      status: 400,
      statusText: "Bad Request",
      headers: { "Content-Type": "application/json" },
    });

    const err = await parseApiError(res);

    expect(err.code).toBe("HTTP_ERROR");
    expect(err.message).toBe("plain failure");
  });
});
