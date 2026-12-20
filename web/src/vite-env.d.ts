/// <reference types="vite/client" />


type AppBuildInfo = {
  version: string;
  builtAt: string;
  commit: string;
  branch: string;
  gitDirty: boolean;
  goVersion: string;
  nodeVersion: string;
  platform: string;
  mode: string;
};
declare const __APP_BUILD_INFO__: Readonly<AppBuildInfo>;
