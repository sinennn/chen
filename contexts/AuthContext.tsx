import { configureGoogleSignIn } from '@/lib/auth';
import { syncPushToken, unregisterPushToken } from '@/lib/push-notifications';
import AsyncStorage from '@/lib/storage';
import { api } from '@/lib/api';
import { AppSession, AppUser, interlude } from '@/lib/interlude';
import { createContext, useContext, useEffect, useRef, useState } from 'react';

export interface UserProfile {
  id: string;
  email: string;
  username: string;
  user_tag?: string;
  avatar_id: string;
  is_premium: boolean;
  theme_preference?: string;
  referral_code?: string;
  onboarding_completed_at?: string;
  created_at: string;
}

interface AuthContextType {
  user: AppUser | null;
  profile: UserProfile | null;
  session: AppSession;
  loading: boolean;
  signOut: () => Promise<void>;
  refreshProfile: () => Promise<void>;
}

const AuthContext = createContext<AuthContextType>({
  user: null,
  profile: null,
  session: null,
  loading: true,
  signOut: async () => {},
  refreshProfile: async () => {},
});

export function AuthProvider({ children }: { children: React.ReactNode }) {
  const [user, setUser] = useState<AppUser | null>(null);
  const [profile, setProfile] = useState<UserProfile | null>(null);
  const [session, setSession] = useState<AppSession>(null);
  const [loading, setLoading] = useState(true);
  const profileFetchRef = useRef<Promise<UserProfile | null> | null>(null);

  const PROFILE_CACHE_KEY = 'chen_user_profile';

  const isNonEmpty = (value?: string | null) => typeof value === 'string' && value.trim().length > 0;

  const mergeProfileWithCached = (
    incoming: UserProfile | null,
    cached: UserProfile | null
  ): UserProfile | null => {
    if (!incoming && !cached) {
      return null;
    }

    if (!incoming) {
      return cached;
    }

    if (!cached) {
      return incoming;
    }

    return {
      ...cached,
      ...incoming,
      username: isNonEmpty(incoming.username) ? incoming.username : cached.username,
      user_tag: isNonEmpty(incoming.user_tag) ? incoming.user_tag : cached.user_tag,
      avatar_id: isNonEmpty(incoming.avatar_id) ? incoming.avatar_id : cached.avatar_id,
      email: isNonEmpty(incoming.email) ? incoming.email : cached.email,
      created_at: isNonEmpty(incoming.created_at) ? incoming.created_at : cached.created_at,
      theme_preference: isNonEmpty(incoming.theme_preference) ? incoming.theme_preference : cached.theme_preference,
      referral_code: isNonEmpty(incoming.referral_code) ? incoming.referral_code : cached.referral_code,
      onboarding_completed_at: isNonEmpty(incoming.onboarding_completed_at)
        ? incoming.onboarding_completed_at
        : cached.onboarding_completed_at,
    };
  };

  const loadCachedProfile = async (): Promise<UserProfile | null> => {
    try {
      const raw = await AsyncStorage.getItem(PROFILE_CACHE_KEY);
      if (!raw) return null;
      return JSON.parse(raw) as UserProfile;
    } catch (error) {
      console.error('AuthContext: Failed loading cached profile', error);
      return null;
    }
  };

  const saveCachedProfile = async (profileData: UserProfile | null) => {
    try {
      if (!profileData) {
        await AsyncStorage.removeItem(PROFILE_CACHE_KEY);
        return;
      }

      const existingCached = await loadCachedProfile();
      const mergedProfile = mergeProfileWithCached(profileData, existingCached);
      if (!mergedProfile) {
        await AsyncStorage.removeItem(PROFILE_CACHE_KEY);
        return;
      }

      await AsyncStorage.setItem(PROFILE_CACHE_KEY, JSON.stringify(mergedProfile));
    } catch (error) {
      console.error('AuthContext: Failed saving cached profile', error);
    }
  };

  const fetchUserProfile = async (userId: string): Promise<UserProfile | null> => {
    const cachedProfile = await loadCachedProfile();

    if (profileFetchRef.current) {
      const pendingResult = await profileFetchRef.current;
      return mergeProfileWithCached(pendingResult, cachedProfile);
    }

    const request = (async () => {
      try {
        const data = await api.profile.me();
        const profileResult = mergeProfileWithCached(data, cachedProfile);
        await saveCachedProfile(profileResult);
        return profileResult;
      } catch (error) {
        console.error('AuthContext: Error fetching user profile:', error);
        return cachedProfile;
      } finally {
        profileFetchRef.current = null;
      }
    })();

    profileFetchRef.current = request;
    return request;
  };

  useEffect(() => {
    configureGoogleSignIn();
    let active = true;
    let unsubscribe: (() => void) | undefined;

    const applyUser = async (nextUser: AppUser | null) => {
      if (!active) return;
      setUser(nextUser);
      setSession(nextUser ? { user: nextUser } : null);
      if (nextUser) {
        const userProfile = await fetchUserProfile(nextUser.id);
        if (active && userProfile) setProfile(userProfile);
      } else {
        setProfile(null);
        await saveCachedProfile(null);
      }
      if (active) setLoading(false);
    };

    const init = async () => {
      const cachedProfile = await loadCachedProfile();
      if (active && cachedProfile) setProfile(cachedProfile);
      await interlude.auth.ready;
      if (!active) return;
      unsubscribe = interlude.auth.onChange((nextUser) => { void applyUser(nextUser); });
      await applyUser(interlude.auth.user);
    };

    void init().catch((error) => {
      console.error('AuthContext: Failed restoring Interlude session', error);
      if (active) setLoading(false);
    });

    return () => {
      active = false;
      unsubscribe?.();
    };
  }, []);

  useEffect(() => {
    if (!session?.user) return;

    syncPushToken({ force: true }).catch((error) => {
      console.warn('AuthContext: Push token sync failed', error);
    });
  }, [session?.user?.id]);

  const signOut = async () => {
    try {
      try {
        await unregisterPushToken();
      } catch (error) {
        console.warn('AuthContext: Push token unregister failed', error);
      }
    
      await interlude.auth.signOut();
      
      // Clear local state
      setProfile(null);
      setUser(null);
      setSession(null);
      profileFetchRef.current = null;
      await saveCachedProfile(null);

      // Navigate to login screen
      import('expo-router').then(({ router }) => {
        router.replace('/(auth)/welcome');
      });
      
    } catch (error) {
      console.error('AuthContext: Sign out failed:', error);
      // Still clear local state even if remote sign out fails
      setProfile(null);
      setUser(null);
      setSession(null);
      profileFetchRef.current = null;
      await saveCachedProfile(null);
      
      import('expo-router').then(({ router }) => {
        router.replace('/(auth)/welcome');
      });
    }
  };

  const refreshProfile = async () => {
    if (user) {
      const userProfile = await fetchUserProfile(user.id);
      if (userProfile) {
        setProfile(userProfile);
      }
    }
  };

  return (
    <AuthContext.Provider value={{ user, profile, session, loading, signOut, refreshProfile }}>
      {children}
    </AuthContext.Provider>
  );
}

export const useAuth = () => {
  const context = useContext(AuthContext);
  if (!context) {
    throw new Error('useAuth must be used within an AuthProvider');
  }
  return context;
};
