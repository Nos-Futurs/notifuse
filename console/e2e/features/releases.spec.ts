import { test, expect } from "../fixtures/auth";
test("security updates remain visible when a normal update is dismissed", async ({
  authenticatedPageWithData: page,
}, info) => {
  await page.route("**/api/releases.available", (r) =>
    r.fulfill({
      json: [
        {
          version: "45.1.0-agpl.3",
          summary: "Improved campaign reports",
          security: false,
        },
        {
          version: "45.1.0-agpl.2",
          summary: "Session protection",
          before: "Back up the workspace databases.",
          security: true,
        },
      ],
    }),
  );
  await page.goto("/console/");
  const warning = page
    .locator(".ant-alert-error")
    .filter({ hasText: "Session protection" });
  await expect(warning).toContainText("Back up the workspace databases.");
  await expect(warning.locator("button")).toHaveCount(0);
  await page.screenshot({
    path: info.outputPath("updates.png"),
    animations: "disabled",
  });
  await page
    .locator(".ant-alert-info")
    .filter({ hasText: "Improved campaign reports" })
    .locator("button")
    .click();
  await expect(page.getByText("Improved campaign reports")).toHaveCount(0);
  await page.reload();
  await expect(warning).toBeVisible();
  await expect(page.getByText("Improved campaign reports")).toHaveCount(0);
});
