package dev.myade.app

import com.google.zxing.BarcodeFormat
import com.google.zxing.BinaryBitmap
import com.google.zxing.PlanarYUVLuminanceSource
import com.google.zxing.common.HybridBinarizer
import com.google.zxing.qrcode.QRCodeReader
import com.google.zxing.qrcode.QRCodeWriter
import org.junit.Assert.*
import org.junit.Test
import java.util.Base64

class ProtocolTest {
    private fun encode(ip: List<Int>) = Base64.getUrlEncoder().withoutPadding()
        .encodeToString((ip + (4..17)).map { it.toByte() }.toByteArray())

    @Test fun groupedAndRawCodesAgree() {
        val code = encode(listOf(192,168,0,250))
        val parsed = PairCode.parse(code.chunked(4).joinToString(" "))
        assertEquals("192.168.0.250", parsed.ip)
        assertEquals(code,parsed.value)
        assertArrayEquals((4..13).map { it.toByte() }.toByteArray(),parsed.pin)
    }

    @Test fun privateAddressRanges() {
        listOf(listOf(10,0,1,1),listOf(172,16,1,1),listOf(172,31,254,1)).forEach {
            assertEquals(it.joinToString("."),PairCode.parse(encode(it)).ip)
        }
        listOf(listOf(0,0,0,0),listOf(127,0,0,1),listOf(169,254,1,1),listOf(172,15,1,1),
            listOf(172,32,1,1),listOf(203,0,113,8),listOf(224,0,0,1)).forEach {
            assertThrows(IllegalArgumentException::class.java) { PairCode.parse(encode(it)) }
        }
    }

    @Test fun rejectsNonPairingUrlsAndMalformedValues() {
        val code=encode(listOf(10,2,3,4))
        listOf(code,"https://example.org/$code","myade://pair/v2?code=$code",
            "myade://pair/v1?code=$code&url=ignored").forEach {
            assertThrows(IllegalArgumentException::class.java) { PairCode.parse(it,true) }
        }
        listOf("",code.drop(1),code+"=",code.drop(1)+"+",code.drop(1)+"/").forEach {
            assertThrows(IllegalArgumentException::class.java) { PairCode.parse(it) }
        }
    }

    @Test fun realQrDecodesFromPreviewLuminance() {
        val code=encode(listOf(192,168,7,1))
        val text="myade://pair/v1?code=$code"
        val matrix=QRCodeWriter().encode(text,BarcodeFormat.QR_CODE,512,512)
        val raw=ByteArray(512*512) { if (matrix[it%512,it/512]) 0 else -1 }
        val source=PlanarYUVLuminanceSource(raw,512,512,0,0,512,512,false)
        val decoded=QRCodeReader().decode(BinaryBitmap(HybridBinarizer(source))).text
        assertEquals(code,PairCode.parse(decoded,true).value)
    }

    @Test fun formatAndCredentialValidation() {
        repeat(100) { assertTrue(PairCode.check().matches(Regex("[0-9]{6}"))) }
        assertThrows(IllegalArgumentException::class.java) { LeafTrust(ByteArray(1)) }
        assertThrows(IllegalArgumentException::class.java) { Connection("10.1.1.1",ByteArray(10),"a".repeat(43),true,"PC","0") }
        assertThrows(IllegalArgumentException::class.java) { Connection("10.1.1.1",ByteArray(32),"a".repeat(42)+"\n",true,"PC","0") }
    }
}
