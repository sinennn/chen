import AsyncStorage from '@/lib/storage';
import Constants from 'expo-constants';
import { createClient } from 'interlude-sdk';

const projectId =
  Constants.expoConfig?.extra?.interludeProjectId ??
  process.env.EXPO_PUBLIC_INTERLUDE_PROJECT_ID;
const publishableKey =
  Constants.expoConfig?.extra?.interludePublishableKey ??
  process.env.EXPO_PUBLIC_INTERLUDE_PUBLISHABLE_KEY;

if (!projectId || !publishableKey) {
  throw new Error('Interlude project ID and publishable key are required');
}

export const interlude = createClient({
  projectId,
  publishableKey,
  storage: {
    get: (key) => AsyncStorage.getItem(key),
    set: (key, value) => AsyncStorage.setItem(key, value),
    remove: (key) => AsyncStorage.removeItem(key),
  },
});

export type AppUser = NonNullable<typeof interlude.auth.user>;
export type AppSession = { user: AppUser } | null;
