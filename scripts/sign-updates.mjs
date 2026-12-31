import { createHash, createPrivateKey, createPublicKey, sign } from "node:crypto";
import { readFileSync, writeFileSync } from "node:fs";
import { join } from "node:path";

const dir = process.argv[2];
const key = createPrivateKey({
  key: Buffer.from(process.env.SORYVU_UPDATE_SIGNING_KEY || "", "base64"),
  format: "der", type: "pkcs8",
});
const pub = createPublicKey(key).export({ format: "jwk" });
const expected = readFileSync("internal/update/public.txt", "utf8").trim();
if (pub.crv !== "Ed25519" || Buffer.from(pub.x, "base64url").toString("base64") !== expected) {
  throw new Error("Update signing key mismatch");
}
const { version } = JSON.parse(readFileSync("internal/update/version.json", "utf8"));
for (const file of ["soryvu-setup-" + version + "-amd64.exe", "soryvu-mobile-" + version + ".apk"]) {
  const path = join(dir, file);
  const digest = createHash("sha256").update(readFileSync(path)).digest("hex");
  const data = Buffer.from("Soryvu-v1 " + file + " " + digest);
  writeFileSync(path + ".sig", sign(null, data, key));
}
