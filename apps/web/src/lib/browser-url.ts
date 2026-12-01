export function browserURL(input: string, appOrigin?: string): string {
  const raw = input.trim();
  if (!raw || raw.length > 2048) throw new Error("Enter a web address up to 2048 characters.");
  const url = new URL(/^[a-z][a-z\d+.-]*:/i.test(raw) ? raw : `https://${raw}`);
  if (!["https:", "http:"].includes(url.protocol) || url.username || url.password)
    throw new Error("Use an HTTP or HTTPS address without embedded credentials.");
  const host = url.hostname.toLowerCase();
  if (
    url.origin === appOrigin ||
    host === "localhost" ||
    host.endsWith(".localhost") ||
    host === "[::1]" ||
    host === "0.0.0.0" ||
    /^127\./.test(host)
  )
    throw new Error("Open local NCS pages in your regular browser, not inside this preview.");
  return url.href;
}
