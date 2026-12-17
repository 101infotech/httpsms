package com.httpsms.ui.login

import android.Manifest
import android.content.Context
import android.content.pm.PackageManager
import android.os.Build
import android.telephony.SubscriptionManager
import android.telephony.TelephonyManager
import android.webkit.URLUtil
import androidx.core.content.ContextCompat
import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import com.httpsms.AccountApi
import com.httpsms.BuildConfig
import com.httpsms.Constants
import com.httpsms.HttpSmsApiService
import com.httpsms.PairingParser
import com.httpsms.Settings
import com.httpsms.SmsManagerService
import com.httpsms.validators.PhoneNumberValidator
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import timber.log.Timber
import java.net.URI
import java.net.URISyntaxException

data class LoginUiState(
    val apiKey: String = "",
    val phoneNumberSIM1: String = "",
    val phoneNumberSIM2: String = "",
    val serverUrl: String = "",
    val isLoading: Boolean = false,
    val apiKeyError: String? = null,
    val phoneNumberSIM1Error: String? = null,
    val phoneNumberSIM2Error: String? = null,
    val serverUrlError: String? = null,
    val isDualSim: Boolean = false,
    val loginSuccess: Boolean = false,
    /** "account": sign in and pick a business per SIM; "code": pairing QR or key. */
    val mode: String = "account",
    val email: String = "",
    val password: String = "",
    val accountError: String? = null,
    /** Set once signed in (kept only in memory until the phone is connected). */
    val accountToken: String? = null,
    val accountEmail: String = "",
    val businesses: List<AccountApi.Business> = emptyList(),
    /** Business id per SIM; "" = not used for any business. */
    val sim1Business: String = "",
    val sim2Business: String = ""
)

class LoginViewModel : ViewModel() {
    private val _uiState = MutableStateFlow(LoginUiState())
    val uiState = _uiState.asStateFlow()

    fun initialize(context: Context, defaultServerUrl: String) {
        val isDualSim = SmsManagerService.isDualSIM(context)
        val phoneNumberSIM1 = Settings.getSIM1PhoneNumber(context)
        val phoneNumberSIM2 = Settings.getSIM2PhoneNumber(context)
        
        _uiState.value = _uiState.value.copy(
            isDualSim = isDualSim,
            phoneNumberSIM1 = phoneNumberSIM1,
            phoneNumberSIM2 = phoneNumberSIM2,
            serverUrl = defaultServerUrl
        )
        
        // Try to auto-detect if fields are empty
        if (phoneNumberSIM1.isEmpty() || (isDualSim && phoneNumberSIM2.isEmpty())) {
            autoDetectPhoneNumbers(context)
        }
    }

    fun autoDetectPhoneNumbers(context: Context) {
        if (ContextCompat.checkSelfPermission(context, Manifest.permission.READ_PHONE_STATE) != PackageManager.PERMISSION_GRANTED) {
            Timber.d("READ_PHONE_STATE permission not granted for auto-detecting phone numbers")
            return
        }

        val telephonyManager = context.getSystemService(Context.TELEPHONY_SERVICE) as TelephonyManager
        
        var detectedSIM1 = _uiState.value.phoneNumberSIM1
        var detectedSIM2 = _uiState.value.phoneNumberSIM2

        try {
            val subscriptionManager = if (Build.VERSION.SDK_INT >= 31) {
                context.getSystemService(SubscriptionManager::class.java)
            } else {
                SubscriptionManager.from(context)
            }
            
            val activeSubscriptions = try { subscriptionManager.activeSubscriptionInfoList } catch (e: Exception) { null }
            
            if (detectedSIM1.isEmpty()) {
                val line1Number = try { telephonyManager.line1Number } catch (e: Exception) { null }
                if (!line1Number.isNullOrEmpty()) {
                    detectedSIM1 = line1Number
                } else if (activeSubscriptions != null && activeSubscriptions.isNotEmpty()) {
                    detectedSIM1 = activeSubscriptions[0].number ?: ""
                }
            }

            if (detectedSIM2.isEmpty() && activeSubscriptions != null && activeSubscriptions.size >= 2) {
                detectedSIM2 = activeSubscriptions[1].number ?: ""
            }
            
            Timber.d("Auto-detected numbers - SIM1: $detectedSIM1, SIM2: $detectedSIM2")

        } catch (e: SecurityException) {
            Timber.e(e, "Security exception while auto-detecting phone numbers")
        }

        _uiState.value = _uiState.value.copy(
            phoneNumberSIM1 = detectedSIM1,
            phoneNumberSIM2 = detectedSIM2,
            isDualSim = SmsManagerService.isDualSIM(context)
        )
    }

    fun onApiKeyChange(value: String) {
        _uiState.value = _uiState.value.copy(apiKey = value, apiKeyError = null)
    }

    fun onPhoneNumberSIM1Change(value: String) {
        _uiState.value = _uiState.value.copy(phoneNumberSIM1 = value, phoneNumberSIM1Error = null)
    }

    fun onPhoneNumberSIM2Change(value: String) {
        _uiState.value = _uiState.value.copy(phoneNumberSIM2 = value, phoneNumberSIM2Error = null)
    }

    /** Fill in what a pairing QR or link carries. Returns false when it isn't a pairing code. */
    fun applyPairing(contents: String?): Boolean {
        val p = PairingParser.parse(contents) ?: return false
        _uiState.value = _uiState.value.copy(
            apiKey = p.apiKey ?: _uiState.value.apiKey,
            serverUrl = p.serverUrl ?: _uiState.value.serverUrl,
            serverUrlError = null,
        )
        return true
    }

    fun setMode(mode: String) { _uiState.value = _uiState.value.copy(mode = mode, accountError = null) }
    fun onEmailChange(value: String) { _uiState.value = _uiState.value.copy(email = value, accountError = null) }
    fun onPasswordChange(value: String) { _uiState.value = _uiState.value.copy(password = value, accountError = null) }
    fun pickBusiness(sim: String, businessId: String) {
        _uiState.value = if (sim == Constants.SIM2) _uiState.value.copy(sim2Business = businessId) else _uiState.value.copy(sim1Business = businessId)
    }

    /** Step 1 of "Sign in": check the account and load the businesses it can connect phones for. */
    fun signIn() {
        val st = _uiState.value
        if (st.email.isBlank() || st.password.isBlank()) { _uiState.value = st.copy(accountError = "Enter your email and password"); return }
        _uiState.value = st.copy(isLoading = true, accountError = null)
        viewModelScope.launch {
            try {
                val api = AccountApi(st.serverUrl)
                val (token, list) = withContext(Dispatchers.IO) { val t = api.signIn(st.email, st.password); Pair(t, api.businesses(t)) }
                if (list.isEmpty()) {
                    withContext(Dispatchers.IO) { api.signOut(token) }
                    _uiState.value = _uiState.value.copy(isLoading = false, password = "", accountError = "This account doesn't own or manage any business. Ask the owner to make you an admin.")
                    return@launch
                }
                _uiState.value = _uiState.value.copy(
                    isLoading = false, password = "", accountToken = token, accountEmail = st.email.trim(), businesses = list,
                    sim1Business = list.first().id,
                    sim2Business = if (_uiState.value.isDualSim) list.first().id else "",
                )
            } catch (e: Exception) {
                Timber.e(e, "sign in failed")
                _uiState.value = _uiState.value.copy(isLoading = false, accountError = e.message ?: "Could not sign in")
            }
        }
    }

    fun signOutAccount() {
        val token = _uiState.value.accountToken
        _uiState.value = _uiState.value.copy(accountToken = null, businesses = emptyList(), sim1Business = "", sim2Business = "")
        if (token != null) viewModelScope.launch(Dispatchers.IO) { AccountApi(_uiState.value.serverUrl).signOut(token) }
    }

    /**
     * Step 2 of "Sign in": one key per business. Same business on both SIMs → one line for the whole phone;
     * different businesses → a "SIM 1 only" and a "SIM 2 only" line, each with its own key.
     * Returns the main key and SIM 2's own key (null when SIM 2 goes with the main one).
     */
    private fun keysFromAccount(st: LoginUiState, phone1: String, phone2: String): Pair<String, String?> {
        val api = AccountApi(st.serverUrl)
        val token = st.accountToken ?: throw IllegalStateException("Sign in first")
        val b1 = st.sim1Business
        val b2 = if (st.isDualSim) st.sim2Business else ""
        if (b1.isEmpty() && b2.isEmpty()) throw IllegalStateException("Pick a business for at least one SIM")
        val name = android.os.Build.MODEL ?: "SMS phone"
        return when {
            b1.isNotEmpty() && (b2.isEmpty() || b2 == b1) ->
                Pair(api.deviceKey(token, b1, name, if (st.isDualSim && b2.isEmpty()) Constants.SIM1 else "both", phone1), null)
            b1.isEmpty() -> Pair(api.deviceKey(token, b2, name, Constants.SIM2, phone2), null)
            else -> Pair(api.deviceKey(token, b1, name, Constants.SIM1, phone1), api.deviceKey(token, b2, name, Constants.SIM2, phone2))
        }.also { api.signOut(token) }
    }

    fun onServerUrlChange(value: String) {
        _uiState.value = _uiState.value.copy(serverUrl = value, serverUrlError = null)
    }

    fun login(context: Context, countryCode: String, onGooglePlayServicesError: (String) -> Unit, onFcmTokenMissing: () -> Unit) {
        val currentState = _uiState.value
        
        // Validation logic from LoginActivity.onLoginClick
        if (Settings.getFcmToken(context) == null) {
            onFcmTokenMissing()
            return
        }

        _uiState.value = currentState.copy(isLoading = true)

        viewModelScope.launch {
            val apiKey = currentState.apiKey.trim()
            val serverUrl = currentState.serverUrl.trim()
            val phone1 = currentState.phoneNumberSIM1.trim()
            val phone2 = currentState.phoneNumberSIM2.trim()

            if (!PhoneNumberValidator.isValidPhoneNumber(phone1, countryCode)) {
                _uiState.value = _uiState.value.copy(
                    isLoading = false,
                    phoneNumberSIM1Error = "Enter an international phone number in the E.164 format"
                )
                return@launch
            }

            if (currentState.isDualSim && !PhoneNumberValidator.isValidPhoneNumber(phone2, countryCode)) {
                _uiState.value = _uiState.value.copy(
                    isLoading = false,
                    phoneNumberSIM2Error = "Enter an international phone number in the E.164 format"
                )
                return@launch
            }

            if (!URLUtil.isValidUrl(serverUrl)) {
                 _uiState.value = _uiState.value.copy(
                    isLoading = false,
                    serverUrlError = "Server URL [$serverUrl] is invalid"
                )
                return@launch
            }

            // Debug builds may talk to a server on the development machine over plain http.
            val localDev = BuildConfig.DEBUG && Regex("^http://(10\\.0\\.2\\.2|localhost|127\\.0\\.0\\.1)(:\\d+)?(/.*)?$").matches(serverUrl)
            if (!URLUtil.isHttpsUrl(serverUrl) && !localDev) {
                _uiState.value = _uiState.value.copy(
                    isLoading = false,
                    serverUrlError = "Server URL [$serverUrl] must be HTTPS"
                )
                return@launch
            }

            var sim2Key: String? = null
            var mainKey = apiKey
            if (currentState.mode == "account") {
                try {
                    val keys = withContext(Dispatchers.IO) {
                        keysFromAccount(currentState, PhoneNumberValidator.formatE164(phone1, countryCode), if (currentState.isDualSim) PhoneNumberValidator.formatE164(phone2, countryCode) else "")
                    }
                    mainKey = keys.first
                    sim2Key = keys.second
                    _uiState.value = _uiState.value.copy(accountToken = null)
                } catch (e: Exception) {
                    Timber.e(e, "could not create device keys")
                    _uiState.value = _uiState.value.copy(isLoading = false, accountError = e.message ?: "Could not connect")
                    return@launch
                }
            }

            val authResult = try {
                withContext(Dispatchers.IO) {
                    val service = HttpSmsApiService(mainKey, URI(serverUrl))
                    val e164Phone1 = PhoneNumberValidator.formatE164(phone1, countryCode)
                    val response1 = service.updateFcmToken(e164Phone1, Constants.SIM1, Settings.getFcmToken(context) ?: "")
                    
                    if (response1.second != null || response1.third != null) {
                        return@withContext Pair(response1.second, response1.third)
                    }

                    if (currentState.isDualSim) {
                        val e164Phone2 = PhoneNumberValidator.formatE164(phone2, countryCode)
                        // SIM 2 for another business registers with that business's own key.
                        val sim2Service = if (sim2Key != null) HttpSmsApiService(sim2Key!!, URI(serverUrl)) else service
                        val response2 = sim2Service.updateFcmToken(e164Phone2, Constants.SIM2, Settings.getFcmToken(context) ?: "")
                        return@withContext Pair(response2.second, response2.third)
                    }

                    Pair(null, null)
                }
            } catch (e: URISyntaxException) {
                Timber.e(e, "Invalid URI: $serverUrl")
                Pair(null, "Server URL [$serverUrl] is invalid")
            } catch (e: Exception) {
                Timber.e(e, "Login error")
                Pair(null, "An unexpected error occurred: ${e.message}")
            }

            if (authResult.first != null) {
                _uiState.value = _uiState.value.copy(isLoading = false, apiKeyError = authResult.first)
                return@launch
            }

            if (authResult.second != null) {
                _uiState.value = _uiState.value.copy(isLoading = false, serverUrlError = authResult.second)
                return@launch
            }

            // Save settings
            Settings.setApiKeyAsync(context, mainKey)
            Settings.setSim2ApiKey(context, sim2Key)
            Settings.setServerUrlAsync(context, serverUrl)
            Settings.setSIM1PhoneNumber(context, PhoneNumberValidator.formatE164(phone1, countryCode))
            if (currentState.isDualSim) {
                Settings.setSIM2PhoneNumber(context, PhoneNumberValidator.formatE164(phone2, countryCode))
            }

            _uiState.value = _uiState.value.copy(isLoading = false, loginSuccess = true)
        }
    }
}
