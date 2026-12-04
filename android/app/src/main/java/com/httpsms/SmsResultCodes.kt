package com.httpsms

import android.telephony.SmsManager

/**
 * Maps every documented [SmsManager] RESULT_* code to a stable name and a short
 * human readable hint. The API retries failures whose reason starts with one of
 * the transient names (for example MODEM_ERROR, NO_SERVICE, RADIO_OFF).
 */
internal object SmsResultCodes {
    data class Description(val name: String, val hint: String)

    private val descriptions = mapOf(
        SmsManager.RESULT_ERROR_NONE to Description("ERROR_NONE", "No error was reported by the phone."),
        SmsManager.RESULT_ERROR_GENERIC_FAILURE to Description("GENERIC_FAILURE", "The phone rejected the SMS for an unknown reason."),
        SmsManager.RESULT_ERROR_RADIO_OFF to Description("RADIO_OFF", "The phone radio is turned off."),
        SmsManager.RESULT_ERROR_NULL_PDU to Description("NULL_PDU", "The SMS PDU was empty."),
        SmsManager.RESULT_ERROR_NO_SERVICE to Description("NO_SERVICE", "The phone has no cellular service."),
        SmsManager.RESULT_ERROR_LIMIT_EXCEEDED to Description("LIMIT_EXCEEDED", "Too many SMS messages were sent too quickly."),
        SmsManager.RESULT_ERROR_FDN_CHECK_FAILURE to Description("FDN_CHECK_FAILURE", "Fixed dialing numbers blocked this SMS."),
        SmsManager.RESULT_ERROR_SHORT_CODE_NOT_ALLOWED to Description("SHORT_CODE_NOT_ALLOWED", "The carrier does not allow SMS to this short code."),
        SmsManager.RESULT_ERROR_SHORT_CODE_NEVER_ALLOWED to Description("SHORT_CODE_NEVER_ALLOWED", "The carrier permanently blocks SMS to this short code."),
        SmsManager.RESULT_RADIO_NOT_AVAILABLE to Description("RADIO_NOT_AVAILABLE", "The phone radio is not available right now."),
        SmsManager.RESULT_NETWORK_REJECT to Description("NETWORK_REJECT", "The carrier network rejected the SMS."),
        SmsManager.RESULT_INVALID_ARGUMENTS to Description("INVALID_ARGUMENTS", "The phone rejected the SMS request arguments."),
        SmsManager.RESULT_INVALID_STATE to Description("INVALID_STATE", "The phone is in a state that cannot send SMS."),
        SmsManager.RESULT_NO_MEMORY to Description("NO_MEMORY", "The phone ran out of memory while sending the SMS."),
        SmsManager.RESULT_INVALID_SMS_FORMAT to Description("INVALID_SMS_FORMAT", "The SMS format is invalid."),
        SmsManager.RESULT_SYSTEM_ERROR to Description("SYSTEM_ERROR", "An Android system error stopped the SMS."),
        SmsManager.RESULT_MODEM_ERROR to Description("MODEM_ERROR", "The SIM modem rejected the SMS. Check the SIM has SMS balance and network signal."),
        SmsManager.RESULT_NETWORK_ERROR to Description("NETWORK_ERROR", "A network error stopped the SMS."),
        SmsManager.RESULT_ENCODING_ERROR to Description("ENCODING_ERROR", "The SMS could not be encoded."),
        SmsManager.RESULT_INVALID_SMSC_ADDRESS to Description("INVALID_SMSC_ADDRESS", "The SMS center address is invalid."),
        SmsManager.RESULT_OPERATION_NOT_ALLOWED to Description("OPERATION_NOT_ALLOWED", "The phone does not allow sending this SMS."),
        SmsManager.RESULT_INTERNAL_ERROR to Description("INTERNAL_ERROR", "An internal phone error stopped the SMS."),
        SmsManager.RESULT_NO_RESOURCES to Description("NO_RESOURCES", "The phone has no resources available to send the SMS."),
        SmsManager.RESULT_CANCELLED to Description("CANCELLED", "The SMS send was cancelled."),
        SmsManager.RESULT_REQUEST_NOT_SUPPORTED to Description("REQUEST_NOT_SUPPORTED", "The phone does not support this SMS request."),
        SmsManager.RESULT_NO_BLUETOOTH_SERVICE to Description("NO_BLUETOOTH_SERVICE", "The Bluetooth SMS service is unavailable."),
        SmsManager.RESULT_INVALID_BLUETOOTH_ADDRESS to Description("INVALID_BLUETOOTH_ADDRESS", "The Bluetooth address for this SMS is invalid."),
        SmsManager.RESULT_BLUETOOTH_DISCONNECTED to Description("BLUETOOTH_DISCONNECTED", "The Bluetooth connection for this SMS was lost."),
        SmsManager.RESULT_UNEXPECTED_EVENT_STOP_SENDING to Description("UNEXPECTED_EVENT_STOP_SENDING", "An unexpected event stopped the SMS."),
        SmsManager.RESULT_SMS_BLOCKED_DURING_EMERGENCY to Description("SMS_BLOCKED_DURING_EMERGENCY", "SMS is blocked during an emergency call."),
        SmsManager.RESULT_SMS_SEND_RETRY_FAILED to Description("SMS_SEND_RETRY_FAILED", "The phone's last SMS retry failed."),
        SmsManager.RESULT_REMOTE_EXCEPTION to Description("REMOTE_EXCEPTION", "The phone's SMS service returned an error."),
        SmsManager.RESULT_NO_DEFAULT_SMS_APP to Description("NO_DEFAULT_SMS_APP", "No default SMS app is configured on the phone."),
        SmsManager.RESULT_USER_NOT_ALLOWED to Description("USER_NOT_ALLOWED", "The phone user is not allowed to send this SMS."),
        SmsManager.RESULT_RIL_RADIO_NOT_AVAILABLE to Description("RADIO_NOT_AVAILABLE", "The radio is not available right now."),
        SmsManager.RESULT_RIL_SMS_SEND_FAIL_RETRY to Description("RIL_SMS_SEND_FAIL_RETRY", "The modem asked to retry the SMS."),
        SmsManager.RESULT_RIL_NETWORK_REJECT to Description("NETWORK_REJECT", "The carrier network rejected the SMS."),
        SmsManager.RESULT_RIL_INVALID_STATE to Description("RIL_INVALID_STATE", "The modem is in an invalid state for SMS."),
        SmsManager.RESULT_RIL_INVALID_ARGUMENTS to Description("RIL_INVALID_ARGUMENTS", "The modem rejected the SMS arguments."),
        SmsManager.RESULT_RIL_NO_MEMORY to Description("RIL_NO_MEMORY", "The modem ran out of memory."),
        SmsManager.RESULT_RIL_REQUEST_RATE_LIMITED to Description("RIL_REQUEST_RATE_LIMITED", "The modem rate limited the SMS request."),
        SmsManager.RESULT_RIL_INVALID_SMS_FORMAT to Description("RIL_INVALID_SMS_FORMAT", "The modem rejected the SMS format."),
        SmsManager.RESULT_RIL_SYSTEM_ERR to Description("RIL_SYSTEM_ERR", "The modem reported a system error."),
        SmsManager.RESULT_RIL_ENCODING_ERR to Description("RIL_ENCODING_ERR", "The modem could not encode the SMS."),
        SmsManager.RESULT_RIL_INVALID_SMSC_ADDRESS to Description("RIL_INVALID_SMSC_ADDRESS", "The SMS center address is invalid."),
        SmsManager.RESULT_RIL_MODEM_ERR to Description("MODEM_ERROR", "The SIM modem rejected the SMS. Check the SIM has SMS balance and network signal."),
        SmsManager.RESULT_RIL_NETWORK_ERR to Description("RIL_NETWORK_ERR", "The modem reported a network error."),
        SmsManager.RESULT_RIL_INTERNAL_ERR to Description("RIL_INTERNAL_ERR", "The modem reported an internal error."),
        SmsManager.RESULT_RIL_REQUEST_NOT_SUPPORTED to Description("RIL_REQUEST_NOT_SUPPORTED", "The modem does not support this SMS request."),
        SmsManager.RESULT_RIL_INVALID_MODEM_STATE to Description("RIL_INVALID_MODEM_STATE", "The modem is in an invalid state."),
        SmsManager.RESULT_RIL_NETWORK_NOT_READY to Description("RIL_NETWORK_NOT_READY", "The mobile network is not ready yet."),
        SmsManager.RESULT_RIL_OPERATION_NOT_ALLOWED to Description("RIL_OPERATION_NOT_ALLOWED", "The modem does not allow this SMS operation."),
        SmsManager.RESULT_RIL_NO_RESOURCES to Description("RIL_NO_RESOURCES", "The modem has no resources available."),
        SmsManager.RESULT_RIL_CANCELLED to Description("RIL_CANCELLED", "The modem cancelled the SMS."),
        SmsManager.RESULT_RIL_SIM_ABSENT to Description("RIL_SIM_ABSENT", "No SIM card is present in the phone."),
        SmsManager.RESULT_RIL_SIMULTANEOUS_SMS_AND_CALL_NOT_ALLOWED to Description("RIL_SIMULTANEOUS_SMS_AND_CALL_NOT_ALLOWED", "The modem cannot send an SMS during this call."),
        SmsManager.RESULT_RIL_ACCESS_BARRED to Description("RIL_ACCESS_BARRED", "The carrier barred access for this SMS."),
        SmsManager.RESULT_RIL_BLOCKED_DUE_TO_CALL to Description("RIL_BLOCKED_DUE_TO_CALL", "The modem blocked the SMS because of a call."),
        SmsManager.RESULT_RIL_GENERIC_ERROR to Description("RIL_GENERIC_ERROR", "The modem rejected the SMS for an unknown reason."),
        SmsManager.RESULT_RIL_INVALID_RESPONSE to Description("RIL_INVALID_RESPONSE", "The modem returned an invalid response."),
        SmsManager.RESULT_RIL_SIM_PIN2 to Description("RIL_SIM_PIN2", "The SIM PIN2 is required to send this SMS."),
        SmsManager.RESULT_RIL_SIM_PUK2 to Description("RIL_SIM_PUK2", "The SIM PUK2 is required to unlock SMS."),
        SmsManager.RESULT_RIL_SUBSCRIPTION_NOT_AVAILABLE to Description("RIL_SUBSCRIPTION_NOT_AVAILABLE", "The SIM subscription is not available."),
        SmsManager.RESULT_RIL_SIM_ERROR to Description("RIL_SIM_ERROR", "The SIM reported an error."),
        SmsManager.RESULT_RIL_INVALID_SIM_STATE to Description("RIL_INVALID_SIM_STATE", "The SIM is in an invalid state."),
        SmsManager.RESULT_RIL_NO_SMS_TO_ACK to Description("RIL_NO_SMS_TO_ACK", "The modem has no SMS to acknowledge."),
        SmsManager.RESULT_RIL_SIM_BUSY to Description("RIL_SIM_BUSY", "The SIM is busy. Try again shortly."),
        SmsManager.RESULT_RIL_SIM_FULL to Description("RIL_SIM_FULL", "The SIM storage is full."),
        SmsManager.RESULT_RIL_NO_SUBSCRIPTION to Description("RIL_NO_SUBSCRIPTION", "The modem has no active subscription."),
        SmsManager.RESULT_RIL_NO_NETWORK_FOUND to Description("RIL_NO_NETWORK_FOUND", "No mobile network was found."),
        SmsManager.RESULT_RIL_DEVICE_IN_USE to Description("RIL_DEVICE_IN_USE", "The modem is in use by another operation."),
        SmsManager.RESULT_RIL_ABORTED to Description("RIL_ABORTED", "The modem aborted the SMS."),
        SmsManager.RESULT_SMS_SEND_FAILED_AFTER_MAX_RETRY to Description("SMS_SEND_FAILED_AFTER_MAX_RETRY", "The SMS failed after the maximum number of retries."),
    )

    /**
     * Builds the failure reason sent to the API using the
     * "<NAME> (<code>): <hint>" format.
     */
    fun failureReason(code: Int, radioError: Int = -1): String {
        val description = descriptions[code] ?: Description("UNKNOWN", "The phone returned an unrecognized SMS result.")
        val reason = "${description.name} ($code): ${description.hint}"
        return if (radioError >= 0) "$reason [radio $radioError]" else reason
    }
}
