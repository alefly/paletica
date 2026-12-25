using System.Windows;
using System.Windows.Media;
using System.Windows.Media.Imaging;
namespace PaleticaStudio.Core;

public static class Imaging
{
    public static BitmapSource Load(string path)
    {
        using var stream=File.OpenRead(path);
        var frame=BitmapDecoder.Create(stream,BitmapCreateOptions.PreservePixelFormat,BitmapCacheOption.OnLoad).Frames[0];
        if((long)frame.PixelWidth*frame.PixelHeight>100_000_000)throw new InvalidOperationException("Изображение слишком велико для памяти редактора. Сначала уменьшите его до 100 Мп или меньше.");
        BitmapSource source=frame;
        if(frame.Metadata is BitmapMetadata metadata)
        {
            object? orientation=null;
            foreach(var query in new[]{"/app1/ifd/{ushort=274}","/ifd/{ushort=274}"})try{if(metadata.ContainsQuery(query))orientation=metadata.GetQuery(query);}catch{}
            if(orientation!=null)
            {
                var value=Convert.ToInt32(orientation,CultureInfo.InvariantCulture);
                var matrix=value switch
                {
                    2=>new Matrix(-1,0,0,1,0,0),3=>new Matrix(-1,0,0,-1,0,0),4=>new Matrix(1,0,0,-1,0,0),
                    5=>new Matrix(0,1,1,0,0,0),6=>new Matrix(0,1,-1,0,0,0),7=>new Matrix(0,-1,-1,0,0,0),8=>new Matrix(0,-1,1,0,0,0),_=>Matrix.Identity
                };
                if(!matrix.IsIdentity)source=new TransformedBitmap(source,new MatrixTransform(matrix));
            }
        }
        return Opaque(source);
    }
    public static BitmapSource Decode(byte[] png)
    {
        using var s=new MemoryStream(png,false);return Opaque(BitmapDecoder.Create(s,BitmapCreateOptions.PreservePixelFormat,BitmapCacheOption.OnLoad).Frames[0]);
    }
    static BitmapSource Opaque(BitmapSource source)
    {
        var converted=new FormatConvertedBitmap(source,PixelFormats.Bgra32,null,0);
        int w=converted.PixelWidth,h=converted.PixelHeight;var pixels=new byte[w*h*4];converted.CopyPixels(pixels,w*4,0);
        for(int i=0;i<pixels.Length;i+=4)
        {
            int a=pixels[i+3];for(int j=0;j<3;j++)pixels[i+j]=(byte)((pixels[i+j]*a+255*(255-a)+127)/255);pixels[i+3]=255;
        }
        return FromPixels(new(w,h,pixels));
    }
    public static BitmapSource Crop(BitmapSource source,CropBox crop,int maxSide=0)
    {
        ValidateCrop(crop,source.PixelWidth,source.PixelHeight);
        BitmapSource result=new CroppedBitmap(source,new Int32Rect(crop.X,crop.Y,crop.Side,crop.Side));
        if(maxSide>0&&crop.Side>maxSide)result=new TransformedBitmap(result,new ScaleTransform((double)maxSide/crop.Side,(double)maxSide/crop.Side));
        result=new FormatConvertedBitmap(result,PixelFormats.Bgra32,null,0);result.Freeze();return result;
    }
    public static void ValidateCrop(CropBox crop,int width,int height)
    {
        if(crop.Side<1||crop.X<0||crop.Y<0||crop.Side>width||crop.Side>height||crop.X>width-crop.Side||crop.Y>height-crop.Side)throw new FormatException("Квадрат обрезки выходит за границы изображения.");
    }
    public static ImagePixels Pixels(BitmapSource source)
    {
        var c=source.Format==PixelFormats.Bgra32?source:new FormatConvertedBitmap(source,PixelFormats.Bgra32,null,0);
        var data=new byte[c.PixelWidth*c.PixelHeight*4];c.CopyPixels(data,c.PixelWidth*4,0);return new(c.PixelWidth,c.PixelHeight,data);
    }
    public static BitmapSource FromPixels(ImagePixels pixels)
    {
        var bitmap=BitmapSource.Create(pixels.Width,pixels.Height,96,96,PixelFormats.Bgra32,null,pixels.Bgra,pixels.Width*4);bitmap.Freeze();return bitmap;
    }
    public static byte[] Png(BitmapSource source)
    {
        var encoder=new PngBitmapEncoder();encoder.Frames.Add(BitmapFrame.Create(source));using var memory=new MemoryStream();encoder.Save(memory);return memory.ToArray();
    }
    public static BitmapSource Raster(Draft draft)
    {
        var colours=draft.Palette.Select(s=>System.Windows.Media.ColorConverter.ConvertFromString(s.Hex)).Cast<System.Windows.Media.Color>().ToArray();
        var pixels=new byte[draft.Side*draft.Side*4];
        for(int p=0;p<draft.Labels.Length;p++){var c=colours[draft.Labels[p]];pixels[p*4]=c.B;pixels[p*4+1]=c.G;pixels[p*4+2]=c.R;pixels[p*4+3]=255;}
        return FromPixels(new(draft.Side,draft.Side,pixels));
    }
}
