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

    @Test fun promptsArePlainBoundedUnicode() {
        assertTrue(validPrompt("📱".repeat(4000)))
        assertFalse(validPrompt("📱".repeat(4001)))
        assertFalse(validPrompt("  \t /send"))
        assertFalse(validPrompt("abc\u0000"))
        assertFalse(validPrompt("\uD800"))
        assertFalse(validPrompt("  "))
        assertTrue(validPrompt("文字\n下一行\t说明"))
    }

    private val ask = Pending("action","question","选一个","原文",
        listOf(Choice("choice-a","同名"),Choice("choice-b","同名")),true,false,true)

    @Test fun singleAnswerIsUnambiguous() {
        assertTrue(ask.accepts("answer", Answers(listOf("choice-b"))))
        assertTrue(ask.accepts("answer", Answers(text="自定义")))
        assertFalse(ask.accepts("answer", Answers(listOf("choice-a"),"自定义")))
        assertFalse(ask.accepts("answer", Answers(listOf("同名"))))
        assertFalse(ask.accepts("answer", Answers(listOf("choice-a","choice-b"))))
        assertFalse(ask.copy(freeText=false).accepts("answer", Answers(text="其他")))
        assertFalse(ask.accepts("allow",null))
    }

    @Test fun multipleChoiceHasExactIds() {
        val many=ask.copy(multi=true)
        assertTrue(many.accepts("answer",Answers(listOf("choice-a","choice-b"),"说明")))
        assertFalse(many.accepts("answer",Answers(listOf("choice-a","choice-a"))))
        assertFalse(many.accepts("answer",Answers()))
        assertFalse(many.accepts("answer",Answers(text="一句\u0000话")))
        assertFalse(many.copy(supported=false).accepts("answer",Answers(text="提交")))
    }

    @Test fun approvalSupportsOnlySingleExplicitDecision() {
        val allow=Pending("request","approval","Run action","Review\nall details",emptyList(),false,false,true)
        assertTrue(allow.accepts("allow",null))
        assertTrue(allow.accepts("deny",null))
        assertFalse(allow.accepts("always",null))
        assertFalse(allow.accepts("allow",Answers()))
        assertFalse(allow.copy(supported=false).accepts("allow",null))
        assertFalse(allow.copy(kind="unknown").accepts("allow",null))
        assertFalse(allow.copy(choices=ask.choices).accepts("deny",null))
    }

    @Test fun oldServerIsReadOnlyAndPendingRequiresPermission() {
        val parser=Wire()
        val old=org.json.JSONObject("""{"messages":[{"role":"assistant","text":"你好"}]}""")
        val view=parser.parseChat(old,false)
        assertFalse(view.sendReady)
        assertEquals("你好",view.messages.single().text)
        assertTrue(view.pending.isEmpty())
        val current=org.json.JSONObject("""{"sendReady":true,"pending":[
            {"kind":"approval","id":"action","title":"标题","details":"完整输出","supported":true}]}""")
        assertTrue(parser.parseChat(current,false).pending.isEmpty())
        assertEquals("完整输出",parser.parseChat(current,true).pending.single().details)
        assertFalse(parser.parseChat(current,true).sendReady)
        val off=Connection("10.0.0.1",ByteArray(32),"x".repeat(43),true,"Desktop","0.1.0")
        assertFalse(off.sendEnabled)
        assertFalse(off.resolveEnabled)
        assertThrows(IllegalArgumentException::class.java) { parser.send(off,"chat","message","req") }
        assertThrows(IllegalArgumentException::class.java) { parser.resolve(off,"chat",ask,"answer",Answers(text="hello"),"req") }
    }
}
