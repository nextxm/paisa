/// <reference types="@sveltejs/kit" />

declare const __BUILD_INFO__: {
  version: string;
  commitHash: string;
  branch: string;
  tag: string;
  buildDate: string;
};

declare module "xlsx-populate";
