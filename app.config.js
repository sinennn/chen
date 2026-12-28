import 'dotenv/config';

export default ({ config }) => ({
  ...config,
  ios: {
    ...config.ios,
    appleTeamId: process.env.APPLE_TEAM_ID,
    bundleIdentifier: process.env.IOS_BUNDLE_ID,
    googleServicesFile: process.env.IOS_GOOGLE_SERVICES_FILE,
  },
  android: {
    ...config.android,
    package: process.env.ANDROID_PACKAGE,
  },
  extra: {
    ...config.extra,
    interludeProjectId: process.env.INTERLUDE_PROJECT_ID,
    interludePublishableKey: process.env.INTERLUDE_PUBLISHABLE_KEY,
    eas: {
      projectId: process.env.EAS_PROJECT_ID,
    },
  },
});
