# Chen App Setup Guide

## Quick Start

1. **Install Dependencies**
   ```bash
   npm install
   ```

2. **Environment Setup**
   - Copy `.env.example` to `.env`
   - Update the placeholder values with your actual API keys when ready

3. **Start Development Server**
   ```bash
   npm start
   ```

4. **Run on Device/Simulator**
   ```bash
   npm run ios     # iOS simulator
   npm run android # Android emulator
   ```

## Interlude Configuration

The frontend uses Interlude for sign-in and the Go backend uses the same project for data and file storage. Set these values in `.env`:

- `INTERLUDE_PROJECT_ID`
- `INTERLUDE_PUBLISHABLE_KEY`
- `INTERLUDE_SECRET_KEY` (server only; never bundled into the app)

The Expo app config exposes only the project ID and publishable key to the frontend. The Go server reads all three values from its environment.

## Next Steps

1. **Configure Interlude authentication**
   - Enable the Google and Apple providers in the Interlude project.
   - Add the matching Google OAuth client IDs and Apple configuration to the native app/provider settings.

2. **Configure Music Platform APIs**
   - Set up Spotify Developer account and get client ID
   - Configure Apple Music API keys
   - Set up Audiomack API access

3. **Google Sign-in Configuration**
   - Google Sign-in uses the native Google Sign-In module and exchanges its ID token with Interlude.
   - Configure the Google OAuth client IDs in the environment variables and Interlude provider settings.

## Development Notes

- The app uses Expo Router for navigation
- All screens are implemented with mock data
- Backend server is in the `server/` directory (Golang + Gin)
- Design system is in `constants/theme.ts`
- Reusable components are in `components/ui/`

## Troubleshooting

If you encounter issues:
1. Clear Expo cache: `npx expo start --clear`
2. Reset Metro bundler: `npx expo start --reset-cache`
3. Reinstall dependencies: `rm -rf node_modules && npm install`
