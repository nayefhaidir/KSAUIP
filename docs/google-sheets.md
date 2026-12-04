# Google Sheets Sync

The integration follows Google's browser OAuth quickstart architecture: load the Google API client and Google Identity Services, request an OAuth access token when the user starts a sync, and call the Sheets API from the browser. This application requests the `spreadsheets` scope because it needs both read and write access. Access tokens stay in memory and are not stored in the KSA database or browser storage.

## One-time Google Cloud setup

1. Create a Google Cloud project and enable the Google Sheets API.
2. Configure Google Auth Platform consent and create an OAuth 2.0 client with application type **Web application**.
3. Add each exact application URL origin to **Authorized JavaScript origins**, including the local URL such as `http://localhost:8088` and the production HTTPS origin.
4. Create an API key, restrict it to the Google Sheets API, and add the same website origin restrictions.
5. Share the target spreadsheet with the Google account that will authorize sync. Grant Editor access if Push will be used.
6. Put the OAuth Client ID and restricted API key into `.env`:

   ```dotenv
   VITE_GOOGLE_CLIENT_ID=123456789-example.apps.googleusercontent.com
   VITE_GOOGLE_API_KEY=restricted-browser-api-key
   ```

7. Rebuild/redeploy the frontend so Vite embeds those public browser credentials. Do not put an OAuth client secret or access token in frontend configuration.

## Sheet format and behavior

On **Sinkronisasi Google Sheets**, enter a Spreadsheet ID and tab name. The format is the same A–AE header and column sequence as **Ekspor Excel** from Dasbor KSA. Use Push once to initialize an empty tab in this format if needed.

- **Pull** reads the header and rows, matches employees by NIP, adds new NIPs, and updates matching rows. It validates all rows before applying the database transaction. Rows absent from the sheet are retained in the database.
- **Push** writes the current database snapshot to A–AE and blanks any old trailing rows in that region. It does not modify columns outside A–AE.
- Both directions recalculate K, S, A, final score, and classification from the eight indicator columns in the database.
- The latest operation, status, row count, actor, timestamp, sheet ID, range, and outcome are stored in the database and displayed in the sync page.

The browser OAuth flow is based on [Google's JavaScript quickstart](https://developers.google.com/workspace/sheets/api/quickstart/js). Google notes that the quickstart authentication is simplified for testing and recommends reviewing production authentication choices; restrict the API key and OAuth origins as above.

The topbar shows the last Google Sheets operation recorded by the API (not a live comparison with the remote sheet). It refreshes periodically and omits the spreadsheet ID. The full integration page remains available to data managers and administrators.
