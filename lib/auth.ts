import { GoogleSignin, statusCodes } from '@react-native-google-signin/google-signin';
import * as AppleAuthentication from 'expo-apple-authentication';
import { AppUser, interlude } from '@/lib/interlude';

export type AuthResult = {
  user: AppUser | null;
  session: { user: AppUser } | null;
  error: string | null;
};

const success = (user: AppUser): AuthResult => ({ user, session: { user }, error: null });
const failure = (error: unknown): AuthResult => ({
  user: null,
  session: null,
  error: error instanceof Error ? error.message : String(error),
});

export function configureGoogleSignIn() {
  GoogleSignin.configure({
    webClientId: process.env.EXPO_PUBLIC_GOOGLE_WEB_CLIENT_ID,
    iosClientId: process.env.EXPO_PUBLIC_GOOGLE_IOS_CLIENT_ID,
    scopes: ['profile', 'email'],
  });
}

export async function signInWithGoogle(): Promise<AuthResult> {
  try {
    await GoogleSignin.hasPlayServices();
    const userInfo = await GoogleSignin.signIn();
    const idToken = userInfo.data?.idToken;
    if (!idToken) throw new Error('No ID token from Google');
    return success(await interlude.auth.signInWithGoogleNative(idToken));
  } catch (error: any) {
    if (error?.code === statusCodes.SIGN_IN_CANCELLED) return failure('cancelled');
    if (error?.code === statusCodes.IN_PROGRESS) return failure('in_progress');
    return failure(error);
  }
}

export async function signOut() {
  try { await GoogleSignin.signOut(); } catch { /* No Google session is normal. */ }
  await interlude.auth.signOut();
}

export async function getCurrentSession() {
  await interlude.auth.ready;
  const user = interlude.auth.user;
  const accessToken = await interlude.auth.getAccessToken();
  return user && accessToken ? { access_token: accessToken, user } : null;
}

export async function getCurrentUser() {
  await interlude.auth.ready;
  return interlude.auth.getUser();
}

export async function signInWithEmail(email: string, password: string): Promise<AuthResult> {
  try { return success(await interlude.auth.signIn({ email, password })); }
  catch (error) { return failure(error); }
}

export async function signUpWithEmail(email: string, password: string): Promise<AuthResult> {
  try { return success(await interlude.auth.signUp({ email, password })); }
  catch (error) { return failure(error); }
}

export async function signInWithApple(): Promise<AuthResult> {
  try {
    if (!(await AppleAuthentication.isAvailableAsync())) {
      throw new Error('Apple Sign-In is not available on this device');
    }
    const credential = await AppleAuthentication.signInAsync({
      requestedScopes: [
        AppleAuthentication.AppleAuthenticationScope.FULL_NAME,
        AppleAuthentication.AppleAuthenticationScope.EMAIL,
      ],
    });
    if (!credential.identityToken) throw new Error('No identity token from Apple');
    return success(await interlude.auth.signInWithAppleNative(credential.identityToken, {
      givenName: credential.fullName?.givenName ?? undefined,
      familyName: credential.fullName?.familyName ?? undefined,
    }));
  } catch (error: any) {
    if (error?.code === 'ERR_REQUEST_CANCELED') return failure('cancelled');
    if (error?.code === 1000) {
      return failure('Apple Sign-In failed. Please try again or use a different sign-in method.');
    }
    console.error('Apple Sign-In error:', error);
    return failure(error);
  }
}
