package com.httpsms

import com.beust.klaxon.Json
import com.beust.klaxon.Klaxon

data class ResponseMessage (
    val data: Message,
    val message: String,
    val status: String
) {
    companion object {
        fun fromJson(json: String) = Klaxon().parse<ResponseMessage>(json)
    }
}
data class ResponsePhone (
    val data: Phone,
    val message: String,
    val status: String,
) {
    companion object {
        fun fromJson(json: String) = Klaxon().parse<ResponsePhone>(json)
    }
}

data class ResponsePhones (
    val data: List<Phone>?,
    val message: String,
    val status: String,
) {
    companion object {
        fun fromJson(json: String) = Klaxon().parse<ResponsePhones>(json)
    }
}

data class Phone (
    val id: String,

    @Json(name = "user_id")
    val userID: String,

    @Json(name = "phone_number")
    val phoneNumber: String? = null,

    @Json(name = "previous_phone_number")
    val previousPhoneNumber: String? = null,

    val sim: String? = null,

    val name: String? = null,

    /** The company this key sends for (Saubhagya AI). */
    @Json(name = "company_name")
    val companyName: String? = null,
)

data class Message (
    val contact: String,
    val content: String,
    val sim: String,

    @Json(name = "created_at")
    val createdAt: String,

    @Json(name = "failure_reason")
    val failureReason: String?,

    val id: String,

    @Json(name = "last_attempted_at")
    val lastAttemptedAt: String?,

    @Json(name = "order_timestamp")
    val orderTimestamp: String,

    val owner: String,

    @Json(name = "received_at")
    val receivedAt: String?,

    val encrypted: Boolean,

    @Json(name = "request_received_at")
    val requestReceivedAt: String,

    @Json(name = "send_time")
    val sendTime: Long?,

    @Json(name = "sent_at")
    val sentAt: String?,

    val status: String,
    val type: String,

    @Json(name = "updated_at")
    val updatedAt: String,

    val attachments: List<String>? = null
)

data class ReceivedAttachment(
    val name: String,
    @Json(name = "content_type")
    val contentType: String,
    val content: String
)

data class ReceivedMessageRequest(
    val sim: String,
    val from: String,
    val to: String,
    val content: String,
    val encrypted: Boolean,
    val timestamp: String,
    val attachments: List<ReceivedAttachment>? = null
)
