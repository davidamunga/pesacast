import { version } from "../../desktop/package.json";

export const REPO = "https://github.com/davidamunga/pesacast";
export const RELEASES = `${REPO}/releases`;
/** The Android app itself. The phone and desktop apps share a version, and each release keeps its files. */
export const APK = `${RELEASES}/download/pesacast@${version}/pesacast-${version}.apk`;
export const ISSUES = `${REPO}/issues/new/choose`;
